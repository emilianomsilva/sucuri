; Sucuri Windows installer (Inno Setup 6).
; Built by scripts/package_windows.sh with release version/build metadata.

#ifndef AppVersion
  #define AppVersion "0.1.2"
#endif
#ifndef AppNumericVersion
  #define AppNumericVersion "0.1.2"
#endif
#ifndef BuildDate
  #define BuildDate ""
#endif
#ifndef StageDir
  #define StageDir "..\..\dist\sucuri-windows-x86_64"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\dist"
#endif

[Setup]
AppId={{6E4D0C56-7D1F-4E8D-9B62-0C7D9A4E5B10}
AppName=Sucuri
AppVersion={#AppVersion}
#if BuildDate != ""
AppVerName=Sucuri {#AppVersion} (build {#BuildDate})
#else
AppVerName=Sucuri {#AppVersion}
#endif
AppPublisher=Emiliano M. Silva
AppPublisherURL=https://github.com/emilianomsilva/sucuri
AppSupportURL=https://github.com/emilianomsilva/sucuri/issues
AppUpdatesURL=https://github.com/emilianomsilva/sucuri/releases
VersionInfoVersion={#AppNumericVersion}
VersionInfoProductName=Sucuri
VersionInfoProductVersion={#AppNumericVersion}
VersionInfoDescription=Sucuri file navigator installer
DefaultDirName={localappdata}\Programs\Sucuri
DefaultGroupName=Sucuri
DisableProgramGroupPage=yes
DisableDirPage=no
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir={#OutputDir}
OutputBaseFilename=sucuri-windows-x86_64-setup
SetupIconFile=..\..\assets\icons\sucuri.ico
UninstallDisplayIcon={app}\assets\sucuri.ico
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
AllowNoIcons=yes
SetupLogging=yes
; Per-user installation: Start Menu shortcut and uninstall entry are created in
; the current user's profile; silent install: /VERYSILENT /SUPPRESSMSGBOXES /NORESTART.

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#StageDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\Sucuri"; Filename: "{app}\sucuri.exe"; IconFilename: "{app}\assets\sucuri.ico"; WorkingDir: "{app}"; Comment: "Sucuri file navigator"
Name: "{group}\Uninstall Sucuri"; Filename: "{uninstallexe}"; IconFilename: "{app}\assets\sucuri.ico"
Name: "{autodesktop}\Sucuri"; Filename: "{app}\sucuri.exe"; IconFilename: "{app}\assets\sucuri.ico"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\sucuri.exe"; Description: "{cm:LaunchProgram,Sucuri}"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "{sys}\cmd.exe"; Parameters: "/C taskkill /IM sucuri.exe /F >NUL 2>&1"; Flags: runhidden; RunOnceId: "StopSucuri"
Filename: "{sys}\cmd.exe"; Parameters: "/C taskkill /IM sucuri-bridge.exe /F >NUL 2>&1"; Flags: runhidden; RunOnceId: "StopSucuriBridge"
Filename: "{sys}\cmd.exe"; Parameters: "/C taskkill /IM sucuri-worker.exe /F >NUL 2>&1"; Flags: runhidden; RunOnceId: "StopSucuriWorker"
