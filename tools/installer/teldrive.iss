; Inno Setup 6 script for the Teldrive v3 installer.
; Build (from the repository root, after teldrive.exe has been built into dist):
;   ISCC.exe /DVersion=3.0.0 /DSourceExe=<abs path to teldrive.exe> /DOutputDir=<abs dist dir> tools\installer\teldrive.iss
;
; Per-user install: no administrator rights are required. Data lives in
; %LOCALAPPDATA%\Teldrive and is shared with the portable zip; installing,
; upgrading and uninstalling never touch it unless the user explicitly answers
; yes to the uninstall question.

#ifndef Version
  #define Version "0.0.0-dev"
#endif
#ifndef SourceExe
  #define SourceExe "..\..\dist\teldrive-2-win64\teldrive.exe"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\dist"
#endif

[Setup]
; Stable AppId: every later installer upgrades the same installation.
AppId={{8F0C2D7B-5E3B-4B4E-9E29-7C3F6B7D9A11}
AppName=Teldrive
AppVersion={#Version}
AppVerName=Teldrive {#Version}
AppPublisher=Teldrive
DefaultDirName={localappdata}\Programs\Teldrive
DefaultGroupName=Teldrive
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir={#OutputDir}
OutputBaseFilename=Teldrive-Setup-{#Version}
UninstallDisplayIcon={app}\teldrive.exe
UninstallDisplayName=Teldrive {#Version}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
DisableDirPage=no
SetupLogging=yes

[Tasks]
Name: "desktopicon"; Description: "创建桌面快捷方式"; GroupDescription: "快捷方式："
Name: "autostart"; Description: "开机自动启动 Teldrive（后台启动，不打开浏览器）"; GroupDescription: "启动选项："; Flags: unchecked

[Files]
Source: "{#SourceExe}"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\Teldrive"; Filename: "{app}\teldrive.exe"; Comment: "启动 Teldrive 并打开网页界面"
Name: "{group}\卸载 Teldrive"; Filename: "{uninstallexe}"
Name: "{autodesktop}\Teldrive"; Filename: "{app}\teldrive.exe"; Comment: "启动 Teldrive 并打开网页界面"; Tasks: desktopicon

[Registry]
; Matches the Run value the app's own autostart toggle (settings page) manages.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "Teldrive"; ValueData: """{app}\teldrive.exe"" --autostart"; Flags: uninsdeletevalue; Tasks: autostart

[Run]
Filename: "{app}\teldrive.exe"; Description: "立即启动 Teldrive"; Flags: nowait postinstall skipifsilent

[Code]
procedure CurStepChanged(CurStep: TSetupStep);
var
  Existing: String;
begin
  if CurStep = ssPostInstall then
  begin
    // Upgrading from v2.x: the Run value may still point at teldrive-gui.exe.
    // If the user had autostart configured, keep that intent but repair the
    // target even when the optional task above was left unchecked.
    if not WizardIsTaskSelected('autostart') then
      if RegQueryStringValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Run', 'Teldrive', Existing) then
        if Pos('teldrive-gui.exe', LowerCase(Existing)) > 0 then
          RegWriteStringValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Run', 'Teldrive', '"' + ExpandConstant('{app}\teldrive.exe') + '" --autostart');
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    // Data is kept by default. Deleting it requires an explicit "Yes" here.
    if MsgBox('是否同时删除 Teldrive 的全部本机数据？' + #13#10 +
              ExpandConstant('{localappdata}\Teldrive') + #13#10 + #13#10 +
              '选择“否”将保留数据库、登录状态、备份与设置，以后重新安装可直接继续使用。' + #13#10 +
              '选择“是”将永久删除这些数据，无法恢复。', mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then
    begin
      DelTree(ExpandConstant('{localappdata}\Teldrive'), True, True, True);
    end;
  end;
end;
