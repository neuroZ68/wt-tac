; WT-TAC Windows Installer (Inno Setup 6)
; Produces WT-TAC-Setup-<MyAppVersion>-windows-amd64.exe
; Supports per-user install (no admin required) AND silent in-app auto-updates:
;   WT-TAC-Setup.exe /VERYSILENT /CLOSEAPPLICATIONS /RESTARTAPPLICATIONS

#ifndef MyAppVersion
  #define MyAppVersion "1.3.0"
#endif

[Setup]
AppId={{8F9C6C2A-3D4E-4B15-9E71-5A4C2D8E9B01}
AppName=WT-TAC
AppVersion={#MyAppVersion}
AppVerName=WT-TAC v{#MyAppVersion}
AppPublisher=WT-TAC Contributors
AppPublisherURL=https://github.com/neuroZ68/wt-tac
AppSupportURL=https://github.com/neuroZ68/wt-tac/issues
AppUpdatesURL=https://github.com/neuroZ68/wt-tac/releases
VersionInfoVersion={#MyAppVersion}.0
VersionInfoCompany=WT-TAC Contributors
VersionInfoDescription=WT-TAC Setup — War Thunder AWACS Tactical Map & 3D Replay Studio
VersionInfoProductName=WT-TAC
VersionInfoProductVersion={#MyAppVersion}
VersionInfoCopyright=Copyright 2026 WT-TAC Contributors (Apache-2.0 License)
LicenseFile=..\..\LICENSE
DefaultDirName={autopf}\WT-TAC
DefaultGroupName=WT-TAC
OutputDir=..\..\dist
OutputBaseFilename=WT-TAC-Setup-{#MyAppVersion}-windows-amd64
SetupIconFile=..\wt-tac.ico
UninstallDisplayIcon={app}\wt-tac.exe
UninstallDisplayName=WT-TAC (War Thunder Tactical Map & 3D Replay Studio)
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ShowLanguageDialog=auto
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=yes
RestartApplications=yes
DisableProgramGroupPage=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"
Name: "spanish"; MessagesFile: "compiler:Languages\Spanish.isl"
Name: "french"; MessagesFile: "compiler:Languages\French.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

[Files]
Source: "..\..\dist\wt-tac.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\assets\nt-map\*"; DestDir: "{app}\assets\nt-map"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\wt-tac.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\README.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\WT-TAC"; Filename: "{app}\wt-tac.exe"; Parameters: "serve"; WorkingDir: "{app}"; IconFilename: "{app}\wt-tac.ico"; Comment: "WT-TAC · War Thunder Tactical Map & 3D Replay Studio"
Name: "{group}\WT-TAC (Web Browser Mode)"; Filename: "{app}\wt-tac.exe"; Parameters: "serve --web"; WorkingDir: "{app}"; IconFilename: "{app}\wt-tac.ico"; Comment: "Open WT-TAC in your default web browser"
Name: "{group}\Uninstall WT-TAC"; Filename: "{uninstallexe}"
Name: "{autodesktop}\WT-TAC"; Filename: "{app}\wt-tac.exe"; Parameters: "serve"; WorkingDir: "{app}"; IconFilename: "{app}\wt-tac.ico"; Tasks: desktopicon; Comment: "WT-TAC · War Thunder Tactical Map & 3D Replay Studio"

[Run]
Filename: "{app}\wt-tac.exe"; Parameters: "serve"; WorkingDir: "{app}"; Description: "{cm:LaunchProgram,WT-TAC}"; Flags: nowait postinstall skipifsilent
