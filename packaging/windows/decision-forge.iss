; Per-user Windows installer for DecisionForge.
; Build with `npm run build:installer`; the script supplies Version and
; NumericVersion from version.json.

#ifndef Version
  #error Version must be defined (for example /DVersion=0.9.1)
#endif

#ifndef NumericVersion
  #error NumericVersion must be defined (for example /DNumericVersion=0.9.1.0)
#endif

[Setup]
AppId={{0318CE0B-3891-45C1-83F7-FE44EAF65FEA}
AppName=DecisionForge
AppVersion={#Version}
AppVerName=DecisionForge {#Version}
AppPublisher=Roman Kreisel
AppPublisherURL=https://github.com/RomanKreisel/decision-forge
AppSupportURL=https://github.com/RomanKreisel/decision-forge/issues
AppUpdatesURL=https://github.com/RomanKreisel/decision-forge/releases
AppCopyright=Copyright (c) DecisionForge contributors
VersionInfoVersion={#NumericVersion}
VersionInfoProductTextVersion={#Version}
VersionInfoCompany=DecisionForge contributors
VersionInfoDescription=DecisionForge Setup
VersionInfoProductName=DecisionForge
DefaultDirName={userpf}\DecisionForge
DefaultGroupName=DecisionForge
DisableProgramGroupPage=yes
AllowNoIcons=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
OutputDir=..\..\dist-release
OutputBaseFilename=decision-forge-{#Version}-windows-x64-setup
SetupIconFile=..\..\assets\windows\dfcli.ico
UninstallDisplayIcon={app}\DecisionForge.exe
UninstallDisplayName=DecisionForge
LicenseFile=..\..\LICENSE.txt
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
AppMutex=Local\DecisionForge.Launcher
UsePreviousAppDir=yes
UsePreviousTasks=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "addtopath"; Description: "Add dfcli to PATH (lets you run dfcli from a terminal)"; GroupDescription: "Additional options:"

[Files]
Source: "..\..\dfcli.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\DecisionForge.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\README.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\DecisionForge"; Filename: "{app}\DecisionForge.exe"; WorkingDir: "{app}"; Comment: "DecisionForge tray launcher"
Name: "{group}\Uninstall DecisionForge"; Filename: "{uninstallexe}"

[Run]
Filename: "{app}\DecisionForge.exe"; Description: "Launch DecisionForge"; Flags: nowait postinstall skipifsilent

[Code]
const
  EnvironmentKey = 'Environment';
  PathValueName = 'Path';
  WM_SETTINGCHANGE = $001A;
  SMTO_ABORTIFHUNG = $0002;

function SendMessageTimeout(Wnd: HWND; Msg, wParam, lParam, fuFlags, uTimeout: Cardinal;
  var lpdwResult: DWORD): Cardinal;
  external 'SendMessageTimeoutW@user32.dll stdcall';

function NormalizedPath(const Value: String): String;
begin
  Result := Trim(Value);
  while (Length(Result) > 0) and (Result[Length(Result)] = '\') do
    Delete(Result, Length(Result), 1);
  if (Length(Result) >= 2) and (Result[1] = '"') and (Result[Length(Result)] = '"') then
    Result := Copy(Result, 2, Length(Result) - 2);
end;

function SamePath(const Left, Right: String): Boolean;
begin
  Result := Lowercase(NormalizedPath(Left)) = Lowercase(NormalizedPath(Right));
end;

function PathContains(const Paths, Entry: String): Boolean;
var
  Rest, Item: String;
  Separator: Integer;
begin
  Result := False;
  Rest := Paths;
  while Rest <> '' do
  begin
    Separator := Pos(';', Rest);
    if Separator = 0 then
    begin
      Item := Rest;
      Rest := '';
    end
    else
    begin
      Item := Copy(Rest, 1, Separator - 1);
      Rest := Copy(Rest, Separator + 1, Length(Rest));
    end;
    if (Trim(Item) <> '') and SamePath(Item, Entry) then
    begin
      Result := True;
      Exit;
    end;
  end;
end;

function RemovePathEntry(const Paths, Entry: String): String;
var
  Rest, Item: String;
  Separator: Integer;
begin
  Result := '';
  Rest := Paths;
  while Rest <> '' do
  begin
    Separator := Pos(';', Rest);
    if Separator = 0 then
    begin
      Item := Rest;
      Rest := '';
    end
    else
    begin
      Item := Copy(Rest, 1, Separator - 1);
      Rest := Copy(Rest, Separator + 1, Length(Rest));
    end;
    if (Trim(Item) <> '') and not SamePath(Item, Entry) then
    begin
      if Result <> '' then
        Result := Result + ';';
      Result := Result + Item;
    end;
  end;
end;

procedure NotifyEnvironmentChange();
var
  Unused: DWORD;
begin
  SendMessageTimeout(HWND_BROADCAST, WM_SETTINGCHANGE, 0, 0, SMTO_ABORTIFHUNG, 5000, Unused);
end;

procedure AddToPath(const Dir: String);
var
  Paths, Updated: String;
begin
  if not RegQueryStringValue(HKCU, EnvironmentKey, PathValueName, Paths) then
    Paths := '';
  if PathContains(Paths, Dir) then
    Exit;

  if Paths = '' then
    Updated := Dir
  else
    Updated := Paths + ';' + Dir;

  if RegWriteExpandStringValue(HKCU, EnvironmentKey, PathValueName, Updated) then
  begin
    Log('Added ' + Dir + ' to the user PATH.');
    NotifyEnvironmentChange();
  end
  else
    Log('Failed to add ' + Dir + ' to the user PATH.');
end;

procedure RemoveFromPath(const Dir: String);
var
  Paths, Updated: String;
begin
  if not RegQueryStringValue(HKCU, EnvironmentKey, PathValueName, Paths) then
    Exit;
  if not PathContains(Paths, Dir) then
    Exit;

  Updated := RemovePathEntry(Paths, Dir);
  if RegWriteExpandStringValue(HKCU, EnvironmentKey, PathValueName, Updated) then
  begin
    Log('Removed ' + Dir + ' from the user PATH.');
    NotifyEnvironmentChange();
  end
  else
    Log('Failed to remove ' + Dir + ' from the user PATH.');
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
  begin
    if IsTaskSelected('addtopath') then
      AddToPath(ExpandConstant('{app}'))
    else
      RemoveFromPath(ExpandConstant('{app}'));
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
    RemoveFromPath(ExpandConstant('{app}'));
end;
