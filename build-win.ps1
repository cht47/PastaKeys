<#
PastaKeys – baut die Windows-Version (Gegenstück zu build-deb.sh)

  .\build-win.ps1 [-Version 1.2.0]    ohne Angabe gilt die Datei VERSION

Ergebnis in dist\:
  pastakeys_<VERSION>_windows_amd64.exe   das Programm – läuft ohne Installation, eine Datei
  PastaKeys-Setup-<VERSION>.exe           Installer – nur, wenn Inno Setup 6 installiert ist

Zum Bauen nötig: Go >= 1.22 (https://go.dev/dl/). Kein C-Compiler, keine weiteren
Module. Für den Installer zusätzlich Inno Setup 6:  winget install JRSoftware.InnoSetup
Will PowerShell das Skript nicht ausführen:
  powershell -ExecutionPolicy Bypass -File .\build-win.ps1
#>
param([string]$Version)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

function Invoke-Go {
    & go @args
    if ($LASTEXITCODE -ne 0) { throw "go $($args -join ' ') ist fehlgeschlagen" }
}

if (-not $Version) { $Version = (Get-Content VERSION -Raw).Trim() }
if ($Version -notmatch '^[0-9][A-Za-z0-9.+~-]*$') { throw "Ungültige Version: $Version" }
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw "Go fehlt: https://go.dev/dl/" }
foreach ($f in 'LICENSE', 'THIRD_PARTY_LICENSES.md', 'README.md') { if (-not (Test-Path $f)) { throw "$f fehlt" } }

Write-Host "==> Tests"
Invoke-Go vet ./...
Invoke-Go test ./...

$stage = Join-Path ([IO.Path]::GetTempPath()) ("pastakeys-build-" + [guid]::NewGuid().ToString('N'))
$app = Join-Path $stage 'PastaKeys'
New-Item -ItemType Directory -Force $app | Out-Null
$syso = 'rsrc_windows_amd64.syso'
$saved = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }
try {
    Write-Host "==> Symbol, Manifest, Versionsangaben"
    Invoke-Go run ./tools/winres -version $Version -arch amd64 -o $syso -ico "$stage\pastakeys.ico"

    Write-Host "==> Build $Version (windows/amd64)"
    $env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
    Invoke-Go build -trimpath "-ldflags=-s -w -H windowsgui -X main.version=$Version" -o "$app\pastakeys.exe" .
}
finally {
    # Die .syso nicht liegen lassen: sonst hätte jeder spätere "go build" die alte Version drin.
    Remove-Item $syso -ErrorAction SilentlyContinue
    foreach ($k in $saved.Keys) { Set-Item "env:$k" -Value $saved[$k] -ErrorAction SilentlyContinue }
    foreach ($k in $saved.Keys) { if ($null -eq $saved[$k]) { Remove-Item "env:$k" -ErrorAction SilentlyContinue } }
}
# README und Lizenzen nur für den Installer (die .exe hat die Lizenztexte eingebaut)
Copy-Item LICENSE "$app\LICENSE.txt"
Copy-Item THIRD_PARTY_LICENSES.md "$app\THIRD_PARTY_LICENSES.md"
Copy-Item README.md "$app\README.md"

New-Item -ItemType Directory -Force dist | Out-Null
$dist = (Resolve-Path dist).Path
$exe = Join-Path $dist "pastakeys_${Version}_windows_amd64.exe"
Copy-Item "$app\pastakeys.exe" $exe -Force
Write-Host "    $exe"

Write-Host "==> Installer"
$iscc = @(
    (Get-Command iscc.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source),
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
    "$env:ProgramFiles\Inno Setup 6\ISCC.exe",
    "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
) | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
if (-not $iscc) {
    Write-Host "    Inno Setup 6 nicht gefunden – kein Installer gebaut. Installieren: winget install JRSoftware.InnoSetup"
}
else {
    # Herausgeber und Copyright aus der fertigen .exe (stammen aus main.go)
    $vi = (Get-Item "$app\pastakeys.exe").VersionInfo
    $iss = Join-Path $stage 'pastakeys.iss'
    $script = @'
; PastaKeys – Installer (erzeugt von build-win.ps1)
; Installiert ohne Administratorrechte nach %LOCALAPPDATA%\Programs\PastaKeys,
; legt Startmenü-Eintrag und (abwählbar) Autostart an – wie das .deb unter Linux.
#define AppGuid "DDFC6761-E535-431B-BE69-5469D6835EAB"

[Setup]
AppId={{{#AppGuid}}
AppName=PastaKeys
AppVersion={#AppVersion}
AppVerName=PastaKeys {#AppVersion}
AppPublisher={#AppPublisher}
AppCopyright={#AppCopyright}
VersionInfoVersion={#AppVersionNum}
DefaultDirName={autopf}\PastaKeys
DisableProgramGroupPage=yes
DisableDirPage=auto
PrivilegesRequired=lowest
OutputBaseFilename=PastaKeys-Setup-{#AppVersion}
SetupIconFile={#IconFile}
UninstallDisplayIcon={app}\pastakeys.exe
UninstallDisplayName=PastaKeys
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
; Windows 10 1803: ab da kann Windows Unix-Sockets (Steuerung per Kommandozeile)
MinVersion=10.0.17134
CloseApplications=yes
RestartApplications=no

[Languages]
Name: "de"; MessagesFile: "compiler:Languages\German.isl"

[Tasks]
; Bei einem Update nicht fragen: dann gilt, was in den Einstellungen eingestellt ist.
Name: "autostart"; Description: "Beim Anmelden automatisch starten"; Check: not IsUpgrade

[Files]
Source: "{#SourceDir}\pastakeys.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\THIRD_PARTY_LICENSES.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\PastaKeys"; Filename: "{app}\pastakeys.exe"; Parameters: "settings"; Comment: "Zwischenablage als Tastatureingabe tippen"

[Registry]
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "PastaKeys"; ValueData: """{app}\pastakeys.exe"" daemon"; Tasks: autostart

[Run]
Filename: "{app}\pastakeys.exe"; Parameters: "settings"; Description: "PastaKeys jetzt starten"; Flags: postinstall nowait skipifsilent

[UninstallRun]
Filename: "{app}\pastakeys.exe"; Parameters: "quit"; Flags: runhidden; RunOnceId: "PastaKeysQuit"

[Code]
function IsUpgrade: Boolean;
begin
  Result := RegKeyExists(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{{#AppGuid}}_is1');
end;

// Autostart immer entfernen – auch wenn er erst später in den Einstellungen eingeschaltet wurde.
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
  begin
    RegDeleteValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Run', 'PastaKeys');
    RegDeleteValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run', 'PastaKeys');
  end;
end;
'@
    # UTF-8 mit BOM, sonst liest Inno Setup die Umlaute falsch
    [IO.File]::WriteAllText($iss, $script, (New-Object Text.UTF8Encoding $true))
    $num = (($Version -split '[^0-9.]')[0] -split '\.' | Select-Object -First 4) -join '.'
    & $iscc /Q "/DAppVersion=$Version" "/DAppVersionNum=$num" "/DAppPublisher=$($vi.CompanyName)" `
        "/DAppCopyright=$($vi.LegalCopyright)" "/DSourceDir=$app" "/DIconFile=$stage\pastakeys.ico" "/O$dist" $iss
    if ($LASTEXITCODE -ne 0) { throw "Inno Setup ist fehlgeschlagen" }
    Write-Host "    $(Join-Path $dist "PastaKeys-Setup-$Version.exe")"
}

Remove-Item -Recurse -Force $stage
$size = [math]::Round((Get-Item $exe).Length / 1MB, 1)
Write-Host "==> Fertig: $exe ($size MB)"
