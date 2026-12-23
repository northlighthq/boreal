#ifndef Version
  #define Version "0.1.0-dev"
#endif

#ifndef Arch
  #define Arch "amd64"
#endif

#ifndef SourceDir
  #define SourceDir "..\dist\windgate-" + Arch
#endif

#if Arch == "arm64"
  #define Machines "arm64"
  #define SetupName "windgate-" + Version + "-arm64-setup"
#else
  #define Machines "x64compatible"
  #define SetupName "windgate-" + Version + "-setup"
#endif

[Setup]
AppId={{8E6C3F2A-9C3B-4C55-9B7E-2D1F0B6A1C11}
AppName=Windgate
AppVersion={#Version}
AppPublisher=Northlight
AppPublisherURL=https://github.com/northlighthq
AppSupportURL=https://github.com/northlighthq/windgate/issues
AppUpdatesURL=https://github.com/northlighthq/windgate/releases
DefaultDirName={localappdata}\Programs\Windgate
DisableProgramGroupPage=yes
DisableDirPage=yes
UsePreviousAppDir=no
PrivilegesRequired=lowest
OutputBaseFilename={#SetupName}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
SetupIconFile=windgate.ico
UninstallDisplayIcon={app}\windgate.exe
UninstallDisplayName=Windgate
ArchitecturesAllowed={#Machines}
ArchitecturesInstallIn64BitMode={#Machines}
MinVersion=10.0.17763
CloseApplications=force
RestartApplications=no

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#SourceDir}\windgate.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion

[InstallDelete]
Type: filesandordirs; Name: "{localappdata}\Programs\Platty"
Type: files; Name: "{autoprograms}\Platty.lnk"
Type: files; Name: "{autodesktop}\Platty.lnk"
Type: filesandordirs; Name: "{localappdata}\Programs\Boreal"
Type: files; Name: "{autoprograms}\Boreal.lnk"
Type: files; Name: "{autodesktop}\Boreal.lnk"

[Icons]
Name: "{autoprograms}\Windgate"; Filename: "{app}\windgate.exe"
Name: "{autodesktop}\Windgate"; Filename: "{app}\windgate.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\windgate.exe"; Description: "{cm:LaunchProgram,Windgate}"; Flags: nowait postinstall skipifsilent
Filename: "{app}\windgate.exe"; Flags: nowait; Check: IsUpdate

[Code]
function IsUpdate: Boolean;
begin
  Result := Pos('/UPDATE', UpperCase(GetCmdTail)) > 0;
end;
