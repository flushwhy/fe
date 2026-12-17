#ifndef MyAppVersion
  #error MyAppVersion must be supplied with /DMyAppVersion=<version>
#endif

#define AppName "Fe CLI"
#define AppExeName "fe.exe"

[Setup]
AppId={{7B0C3D15-8A7D-4E0D-9A3C-1C9A3C8F7D20}
AppName={#AppName}
AppVersion={#MyAppVersion}
AppPublisher=FlushLabs
DefaultDirName={localappdata}\Programs\Fe CLI
DefaultGroupName=Fe CLI
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ChangesEnvironment=yes
ArchitecturesAllowed=x64
ArchitecturesInstallIn64BitMode=x64
UninstallDisplayName=Fe CLI
UninstallDisplayIcon={app}\fe.exe
OutputDir=..\dist
OutputBaseFilename=fe-{#MyAppVersion}-windows-amd64-setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=no

[Files]
Source: "..\dist\fe-windows-amd64.exe"; DestDir: "{app}"; DestName: "{#AppExeName}"; Flags: ignoreversion

[Code]
function PathHasEntry(const PathValue, Entry: string): Boolean;
var
  Remaining, Part: string;
  Separator: Integer;
begin
  Remaining := PathValue;
  while Remaining <> '' do
  begin
    Separator := Pos(';', Remaining);
    if Separator = 0 then
    begin
      Part := Remaining;
      Remaining := '';
    end
    else
    begin
      Part := Copy(Remaining, 1, Separator - 1);
      Delete(Remaining, 1, Separator);
    end;
    if CompareText(Trim(Part), Entry) = 0 then
    begin
      Result := True;
      Exit;
    end;
  end;
  Result := False;
end;

procedure AddInstallDirToPath;
var
  CurrentPath, InstallDir: string;
begin
  InstallDir := ExpandConstant('{app}');
  if not RegQueryStringValue(HKCU, 'Environment', 'Path', CurrentPath) then
    CurrentPath := '';
  if not PathHasEntry(CurrentPath, InstallDir) then
  begin
    if CurrentPath = '' then
      CurrentPath := InstallDir
    else
      CurrentPath := CurrentPath + ';' + InstallDir;
    RegWriteExpandStringValue(HKCU, 'Environment', 'Path', CurrentPath);
  end;
end;

procedure RemoveInstallDirFromPath;
var
  CurrentPath, NewPath, InstallDir, Remaining, Part: string;
  Separator: Integer;
begin
  if not RegQueryStringValue(HKCU, 'Environment', 'Path', CurrentPath) then
    Exit;

  InstallDir := ExpandConstant('{app}');
  NewPath := '';
  Remaining := CurrentPath;
  while Remaining <> '' do
  begin
    Separator := Pos(';', Remaining);
    if Separator = 0 then
    begin
      Part := Remaining;
      Remaining := '';
    end
    else
    begin
      Part := Copy(Remaining, 1, Separator - 1);
      Delete(Remaining, 1, Separator);
    end;

    if (Trim(Part) <> '') and (CompareText(Trim(Part), InstallDir) <> 0) then
    begin
      if NewPath = '' then
        NewPath := Part
      else
        NewPath := NewPath + ';' + Part;
    end;
  end;

  if NewPath = '' then
    RegDeleteValue(HKCU, 'Environment', 'Path')
  else
    RegWriteExpandStringValue(HKCU, 'Environment', 'Path', NewPath);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
    AddInstallDirToPath;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    RemoveInstallDirFromPath;
end;
