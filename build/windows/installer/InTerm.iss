; InTerm installer (BL-009). Built by scripts\release.ps1, which passes:
;   /DAppVersion=1.1.0  /DStageDir=<dist\InTerm-1.1.0>  /DWebView2Setup=<MicrosoftEdgeWebview2Setup.exe>
; Per-user install, no admin rights: %LOCALAPPDATA%\Programs\InTerm.
; Settings (%APPDATA%\InTerm) are kept on uninstall; agent registrations are removed (intermctl agents remove).

#ifndef AppVersion
  #error Pass /DAppVersion=X.Y.Z (scripts\release.ps1 does)
#endif
#ifndef StageDir
  #error Pass /DStageDir=<staged release folder>
#endif
#ifndef WebView2Setup
  #error Pass /DWebView2Setup=<path to MicrosoftEdgeWebview2Setup.exe>
#endif

#define AppName "InTerm"
#define AppExe "InTerm.exe"
#define RepoURL "https://github.com/ibinfelix/InTerm"

[Setup]
; Never change AppId: it is how upgrades find the existing install.
AppId={{6C777D1A-70F0-4DBE-A2E5-4D7A8035A2A5}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher=ibinfelix
AppPublisherURL={#RepoURL}
AppSupportURL={#RepoURL}/issues
AppUpdatesURL={#RepoURL}/releases
AppCopyright=Copyright (c) 2026 Sergio Abraham Felix
VersionInfoVersion={#AppVersion}.0
VersionInfoProductVersion={#AppVersion}
PrivilegesRequired=lowest
DefaultDirName={autopf}\{#AppName}
DisableProgramGroupPage=yes
DisableDirPage=auto
UsePreviousAppDir=yes
; reinstalling into an existing (e.g. empty leftover) InTerm folder is normal: no "folder already exists" alert
DirExistsWarning=no
UninstallDisplayIcon={app}\{#AppExe}
UninstallDisplayName={#AppName}
SetupIconFile=..\icon.ico
WizardStyle=modern
Compression=lzma2/max
SolidCompression=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
; ConPTY needs Windows 10 1809 or later
MinVersion=10.0.17763
CloseApplications=yes
RestartApplications=no
OutputBaseFilename=InTerm-{#AppVersion}-Setup

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#StageDir}\InTerm.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\intermctl.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\README.md"; DestDir: "{app}"; Flags: ignoreversion
; Microsoft's WebView2 Evergreen bootstrapper: extracted only if the user picks it on the WebView2 page
Source: "{#WebView2Setup}"; DestName: "MicrosoftEdgeWebview2Setup.exe"; Flags: dontcopy

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#AppExe}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExe}"; Description: "{cm:LaunchProgram,{#AppName}}"; Flags: nowait postinstall skipifsilent; Check: WebView2Ready

[UninstallRun]
; DEV-011 / BL-009: unregister the MCP server, hook and skill from Claude Code and Antigravity
Filename: "{app}\intermctl.exe"; Parameters: "agents remove --reset-prompt"; Flags: runhidden waituntilterminated; RunOnceId: "RemoveAgents"

[UninstallDelete]
; the bundled ConPTY that InTerm extracts on first run (DEV-008)
Type: filesandordirs; Name: "{localappdata}\InTerm\conpty"
Type: dirifempty; Name: "{localappdata}\InTerm"
Type: dirifempty; Name: "{app}"

[Code]
const
  WebView2ClientKey = 'Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WebView2DownloadURL = 'https://developer.microsoft.com/microsoft-edge/webview2/';

var
  WebView2Page: TInputOptionWizardPage;
  WebView2Missing: Boolean;

function HasWebView2Version(Root: Integer; SubKey: String): Boolean;
var
  Version: String;
begin
  Result := RegQueryStringValue(Root, SubKey, 'pv', Version) and (Version <> '') and (Version <> '0.0.0.0');
end;

function WebView2Installed(): Boolean;
begin
  Result := HasWebView2Version(HKLM, 'SOFTWARE\WOW6432Node\' + WebView2ClientKey)
    or HasWebView2Version(HKLM, 'SOFTWARE\' + WebView2ClientKey)
    or HasWebView2Version(HKCU, 'Software\' + WebView2ClientKey);
end;

procedure InitializeWizard();
begin
  WebView2Missing := not WebView2Installed();
  if WebView2Missing then
  begin
    WebView2Page := CreateInputOptionPage(wpSelectTasks,
      'Microsoft Edge WebView2 Runtime',
      'InTerm needs the WebView2 Runtime, which is not installed on this PC.',
      'WebView2 is the free Microsoft component that draws InTerm''s window. Windows 11 includes it; ' +
      'some Windows 10 PCs do not. Choose how to get it:',
      True, False);
    WebView2Page.Add('Install it now (recommended). Runs Microsoft''s installer, which downloads the runtime. Needs an internet connection.');
    WebView2Page.Add('I''ll install it myself. Opens Microsoft''s WebView2 download page when setup finishes. InTerm won''t start until it is installed.');
    WebView2Page.SelectedValueIndex := 0;
  end;
end;

// ---- running InTerm instances (smoke test: uninstall left InTerm windows open) ----
// Only processes started from the install folder count: a dev build elsewhere (build\bin) is never touched.
// Restart Manager (CloseApplications) covers installs only, and InTerm's Safe Exit dialog can block a
// polite close, so after the user agrees we end them. Their pills end with them (FR-9 job objects).

function PSQuote(S: String): String;
begin
  Result := S;
  StringChangeEx(Result, '''', '''''', True);
  Result := '''' + Result + '''';
end;

function RunPS(Script: String): Integer;
begin
  if not Exec(ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
    '-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "' + Script + '"', '',
    SW_HIDE, ewWaitUntilTerminated, Result) then
    Result := -1;
end;

function AppProcessFilter(Dir: String): String;
begin
  Result := '@(Get-Process InTerm,intermctl -ErrorAction SilentlyContinue | Where-Object { $_.Path -and $_.Path.StartsWith(' +
    PSQuote(AddBackslash(Dir)) + ', [StringComparison]::OrdinalIgnoreCase) })';
end;

// Asks, then ends InTerm and intermctl processes running from Dir. False = the user said no.
function CloseRunningInTerm(Dir: String; Action: String): Boolean;
begin
  Result := True;
  if (Dir = '') or not DirExists(Dir) then
    Exit;
  if RunPS('exit ' + AppProcessFilter(Dir) + '.Count') <= 0 then
    Exit;
  if SuppressibleMsgBox('InTerm is running. To ' + Action + ', it will be closed, and any commands still ' +
    'running in its pills will stop.' + #13#10#13#10 + 'Close InTerm and continue?',
    mbConfirmation, MB_YESNO, IDYES) <> IDYES then
  begin
    Result := False;
    Exit;
  end;
  RunPS(AppProcessFilter(Dir) + ' | Stop-Process -Force -ErrorAction SilentlyContinue; Start-Sleep -Milliseconds 800');
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  if not CloseRunningInTerm(WizardDirValue(), 'update it') then
    Result := 'InTerm is still running. Close it and run Setup again.';
end;

function InitializeUninstall(): Boolean;
begin
  Result := CloseRunningInTerm(ExpandConstant('{app}'), 'uninstall it');
end;

// Smoke test: the install folder survived uninstall, empty, while the InTerm processes closed above were
// still exiting. Try again once everything else is gone.
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  Tries: Integer;
begin
  if CurUninstallStep <> usPostUninstall then
    Exit;
  for Tries := 1 to 10 do
  begin
    if not DirExists(ExpandConstant('{app}')) or RemoveDir(ExpandConstant('{app}')) then
      Exit;
    Sleep(300);
  end;
end;

function WebView2Ready(): Boolean;
begin
  Result := WebView2Installed();
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
begin
  if (CurStep <> ssPostInstall) or not WebView2Missing then
    Exit;
  if WebView2Page.SelectedValueIndex = 0 then
  begin
    WizardForm.StatusLabel.Caption := 'Installing the Microsoft Edge WebView2 Runtime...';
    ExtractTemporaryFile('MicrosoftEdgeWebview2Setup.exe');
    if not Exec(ExpandConstant('{tmp}\MicrosoftEdgeWebview2Setup.exe'), '/silent /install', '',
      SW_SHOW, ewWaitUntilTerminated, ResultCode) or not WebView2Installed() then
    begin
      SuppressibleMsgBox('The WebView2 Runtime could not be installed (code ' + IntToStr(ResultCode) + '). ' +
        'Microsoft''s download page will open so you can install it yourself.', mbError, MB_OK, IDOK);
      ShellExec('open', WebView2DownloadURL, '', '', SW_SHOWNORMAL, ewNoWait, ResultCode);
    end;
  end
  else
    ShellExec('open', WebView2DownloadURL, '', '', SW_SHOWNORMAL, ewNoWait, ResultCode);
end;
