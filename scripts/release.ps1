<#
.SYNOPSIS
  Builds an InTerm release (BL-009): checks, version-stamped exes, portable zip, installer, checksums.

.DESCRIPTION
  1. Pre-flight: SemVer version, on main, CHANGELOG has "## [X.Y.Z]", tools present (go, npm, wails3, ISCC).
  2. Stamp: frontend/package.json, build/windows/*.info.json and the intermctl manifest, then regenerate both
     .syso resources (icon, manifest, Windows version info). These files belong in the chore(release) commit.
  3. Checks: go vet, go test -race, npm run build (stops at the first failure). -SkipChecks skips them.
  4. Build: dist\InTerm-X.Y.Z\ with InTerm.exe and intermctl.exe (-trimpath, version stamped), LICENSE,
     THIRD_PARTY_NOTICES.md, README.md.
  5. Package: dist\InTerm-X.Y.Z-portable.zip and dist\InTerm-X.Y.Z-Setup.exe (Inno Setup, with Microsoft's
     WebView2 bootstrapper, downloaded once and signature-checked), then dist\SHA256SUMS.txt.
  Never tags, pushes or publishes.

.EXAMPLE
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\release.ps1 -Version 1.1.0
#>
param(
  [Parameter(Mandatory = $true)][string]$Version,
  [switch]$SkipChecks
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root
$Utf8 = New-Object System.Text.UTF8Encoding($false)

function Step([string]$Text) { Write-Host "`n[release] $Text" -ForegroundColor Cyan }
function Fail([string]$Text) { Write-Host "[release] FAILED: $Text" -ForegroundColor Red; exit 1 }
function Invoke-Native([string]$Name, [scriptblock]$Block) {
  $old = $ErrorActionPreference
  $ErrorActionPreference = "Continue" # PS 5.1 turns native stderr lines into errors under Stop
  try { & $Block } finally { $ErrorActionPreference = $old }
  if ($LASTEXITCODE -ne 0) { Fail "$Name (exit $LASTEXITCODE)" }
}
function Set-FileText([string]$Path, [string]$Text) { [IO.File]::WriteAllText((Join-Path $Root $Path), $Text, $Utf8) }
function Get-FileText([string]$Path) { [IO.File]::ReadAllText((Join-Path $Root $Path)) }

# ---- 1. pre-flight ----
Step "Pre-flight for $Version"
if ($Version -notmatch '^\d+\.\d+\.\d+$') { Fail "Version must be X.Y.Z (got '$Version')" }
$env:PATH = "C:\Program Files\Go\bin;$env:USERPROFILE\go\bin;$env:PATH"
foreach ($tool in "go", "npm", "wails3", "git") {
  if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) { Fail "$tool not found on PATH" }
}
$iscc = @(
  (Get-Command ISCC.exe -ErrorAction SilentlyContinue).Source,
  "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe",
  "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
  "$env:ProgramFiles\Inno Setup 6\ISCC.exe"
) | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
if (-not $iscc) { Fail "Inno Setup 6 not found. Install it: winget install JRSoftware.InnoSetup" }
$branch = (git rev-parse --abbrev-ref HEAD).Trim()
if ($branch -ne "main") { Fail "Release from main (on '$branch')" }
if ((Get-FileText "CHANGELOG.md") -notmatch [regex]::Escape("## [$Version]")) {
  Fail "CHANGELOG.md has no '## [$Version]' section. Cut the release first."
}
Write-Host "[release] ISCC: $iscc"

# ---- 2. stamp ----
Step "Stamping version $Version"
$pkg = Get-FileText "frontend\package.json"
Set-FileText "frontend\package.json" ([regex]::Replace($pkg, '"version":\s*"[^"]*"', "`"version`": `"$Version`"", 1))
foreach ($info in "build\windows\info.json", "build\windows\intermctl.info.json") {
  $t = Get-FileText $info
  $t = [regex]::Replace($t, '"(file_version|product_version)":\s*"[^"]*"', "`"`$1`": `"$Version.0`"")
  $t = [regex]::Replace($t, '"(FileVersion|ProductVersion)":\s*"[^"]*"', "`"`$1`": `"$Version`"")
  Set-FileText $info $t
}
$man = Get-FileText "build\windows\intermctl.exe.manifest"
Set-FileText "build\windows\intermctl.exe.manifest" ([regex]::Replace($man, 'version="\d+\.\d+\.\d+\.\d+"', "version=`"$Version.0`"", 1))
Invoke-Native "syso InTerm" { wails3 generate syso -arch amd64 -icon build\windows\icon.ico -manifest build\windows\InTerm.exe.manifest -info build\windows\info.json -out rsrc_windows_amd64.syso | Out-Null }
Invoke-Native "syso intermctl" { wails3 generate syso -arch amd64 -icon build\windows\icon.ico -manifest build\windows\intermctl.exe.manifest -info build\windows\intermctl.info.json -out cmd\intermctl\rsrc_windows_amd64.syso | Out-Null }

# ---- 3. checks ----
if ($SkipChecks) {
  Step "Checks skipped (-SkipChecks)"
} else {
  Step "go vet"
  Invoke-Native "go vet" { go vet ./... }
  Step "go test -race"
  Invoke-Native "go test" { go test -race -count=1 ./internal/... ./cmd/... }
}
Step "Frontend build"
Push-Location frontend
try { Invoke-Native "npm run build" { npm run build } } finally { Pop-Location }

# ---- 4. build ----
$dist = Join-Path $Root "dist"
$stage = Join-Path $dist "InTerm-$Version"
if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
New-Item -ItemType Directory -Force $stage | Out-Null
$ld = "-s -w -X interm/internal/version.Version=$Version"
Step "Building InTerm.exe and intermctl.exe"
Invoke-Native "InTerm.exe" { go build -trimpath -ldflags="$ld -H windowsgui" -o (Join-Path $stage "InTerm.exe") . }
Invoke-Native "intermctl.exe" { go build -trimpath -ldflags="$ld" -o (Join-Path $stage "intermctl.exe") ./cmd/intermctl }
$ctlVersion = (& (Join-Path $stage "intermctl.exe") --version).Trim()
if ($ctlVersion -ne "intermctl v$Version") { Fail "intermctl reports '$ctlVersion', expected 'intermctl v$Version'" }
$fileVersion = (Get-Item (Join-Path $stage "InTerm.exe")).VersionInfo.ProductVersion
if ($fileVersion -ne $Version) { Fail "InTerm.exe file version is '$fileVersion', expected '$Version'" }
foreach ($doc in "LICENSE", "THIRD_PARTY_NOTICES.md", "README.md") {
  if (-not (Test-Path $doc)) { Fail "$doc is missing" }
  Copy-Item $doc $stage
}

# ---- 5. package ----
Step "Portable zip"
$zip = Join-Path $dist "InTerm-$Version-portable.zip"
if (Test-Path $zip) { Remove-Item -Force $zip }
Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $zip

Step "WebView2 bootstrapper"
$wv2 = Join-Path $Root "build\windows\installer\MicrosoftEdgeWebview2Setup.exe" # git-ignored (*.exe)
if (-not (Test-Path $wv2)) {
  Invoke-WebRequest -UseBasicParsing -Uri "https://go.microsoft.com/fwlink/p/?LinkId=2124703" -OutFile $wv2
}
$sig = Get-AuthenticodeSignature $wv2
if ($sig.Status -ne "Valid" -or $sig.SignerCertificate.Subject -notmatch "O=Microsoft Corporation") {
  Remove-Item -Force $wv2
  Fail "WebView2 bootstrapper signature is not a valid Microsoft signature ($($sig.Status))"
}

Step "Installer"
Invoke-Native "ISCC" { & $iscc /Q "/DAppVersion=$Version" "/DStageDir=$stage" "/DWebView2Setup=$wv2" "/O$dist" build\windows\installer\InTerm.iss }
$setup = Join-Path $dist "InTerm-$Version-Setup.exe"
if (-not (Test-Path $setup)) { Fail "Installer not produced: $setup" }

Step "Checksums"
$sums = foreach ($f in $setup, $zip) {
  "{0}  {1}" -f (Get-FileHash -Algorithm SHA256 $f).Hash.ToLower(), (Split-Path -Leaf $f)
}
[IO.File]::WriteAllText((Join-Path $dist "SHA256SUMS.txt"), (($sums -join "`n") + "`n"), $Utf8)

Step "Done"
Get-ChildItem $dist -File | ForEach-Object { "{0,-36} {1,8:N1} MB" -f $_.Name, ($_.Length / 1MB) }
Write-Host "`n[release] Stamped files to commit: frontend\package.json, build\windows\*, rsrc_windows_amd64.syso, cmd\intermctl\rsrc_windows_amd64.syso"
