; PMI Windows 安装包（Inno Setup）
; 由 CI 调用 ISCC 编译：PMI_VERSION=0.3.0 ISCC.exe package/windows.iss

#define AppName "PMI"
; 版本通过环境变量 PMI_VERSION 传入（Git Bash 会把 /D... 当路径转换，故不用 /D）
#ifndef PMI_VERSION
  #define PMI_VERSION GetEnv("PMI_VERSION")
#endif
#if PMI_VERSION == ""
  #define Version "0.0.0"
#else
  #define Version PMI_VERSION
#endif

[Setup]
AppId={{8E5C6E2A-1B7F-4A4D-9E33-6D0C7B2F91A1}
AppName={#AppName}
AppVersion={#Version}
AppVerName={#AppName} {#Version}
AppPublisher=kongjie0325-art
AppPublisherURL=https://github.com/kongjie0325-art/proxy-mac-intel
DefaultDirName={autopf}\PMI
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
OutputDir=..\dist
OutputBaseFilename=PMI-Setup-{#Version}-x64
SetupIconFile=..\assets\appicon.ico
UninstallDisplayIcon={app}\pmi-gui.exe
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=no

[Languages]
Name: "zh"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "创建桌面快捷方式"; GroupDescription: "附加任务:"
Name: "autostart"; Description: "开机自动启动（菜单栏常驻）"; GroupDescription: "附加任务:"; Flags: unchecked

[Files]
Source: "..\dist\pmi-gui.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\pmi.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\mihomo.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\sing-box.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\xray.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\Country.mmdb"; DestDir: "{app}"; Flags: ignoreversion skipifsourcedoesntexist
Source: "..\dist\geoip.dat"; DestDir: "{app}"; Flags: ignoreversion skipifsourcedoesntexist
Source: "..\dist\geosite.dat"; DestDir: "{app}"; Flags: ignoreversion skipifsourcedoesntexist
Source: "..\package\README-windows.txt"; DestDir: "{app}"; DestName: "使用说明.txt"; Flags: ignoreversion skipifsourcedoesntexist

[Icons]
Name: "{group}\PMI"; Filename: "{app}\pmi-gui.exe"
Name: "{group}\卸载 PMI"; Filename: "{uninstallexe}"
Name: "{autodesktop}\PMI"; Filename: "{app}\pmi-gui.exe"; Tasks: desktopicon
Name: "{userstartup}\PMI"; Filename: "{app}\pmi-gui.exe"; Tasks: autostart

[Run]
Filename: "{app}\pmi-gui.exe"; Description: "立即启动 PMI"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "{cmd}"; Parameters: "/c taskkill /F /IM pmi-gui.exe"; Flags: runhidden; RunOnceId: "killgui"
Filename: "{cmd}"; Parameters: "/c taskkill /F /IM mihomo.exe"; Flags: runhidden; RunOnceId: "killmihomo"
Filename: "{cmd}"; Parameters: "/c taskkill /F /IM sing-box.exe"; Flags: runhidden; RunOnceId: "killsingbox"
Filename: "{cmd}"; Parameters: "/c taskkill /F /IM xray.exe"; Flags: runhidden; RunOnceId: "killxray"
