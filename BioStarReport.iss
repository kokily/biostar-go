[Setup]
AppId={{B6E5D3A2-91C4-4E7F-A3D8-5F2C7E8146B9}
AppName=BioStar 근태 보고서
AppVersion=2.1
DefaultDirName={autopf}\BioStarReportGo
DefaultGroupName=BioStar 근태 보고서
OutputDir=output
OutputBaseFilename=BioStarReportGo_Setup
Compression=lzma2
SolidCompression=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=admin

[Languages]
Name: "korean"; MessagesFile: "compiler:Languages\Korean.isl"

[Files]
Source: "BioStarReport.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\BioStar 근태 보고서"; Filename: "{app}\BioStarReport.exe"
Name: "{autodesktop}\BioStar 근태 보고서"; Filename: "{app}\BioStarReport.exe"

[Run]
Filename: "{app}\BioStarReport.exe"; Description: "프로그램 실행"; Flags: nowait postinstall skipifsilent