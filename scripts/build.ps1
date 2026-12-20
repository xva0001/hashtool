param(
    [switch]$SkipShell
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Assert-NativeSuccess {
    param([string]$What)
    if ($LASTEXITCODE -ne 0) {
        throw "$What failed with exit code $LASTEXITCODE"
    }
}

$goVersion = & go version
Assert-NativeSuccess 'go version'
if ($goVersion -notmatch 'go(\d+)\.(\d+)') {
    throw "Could not parse the Go version from '$goVersion'."
}
$major = [int]$Matches[1]
$minor = [int]$Matches[2]
if ($major -lt 1 -or ($major -eq 1 -and $minor -lt 26)) {
    throw "Go 1.26 or newer is required; found '$goVersion'."
}

New-Item -ItemType Directory -Force -Path (Join-Path $root 'build') | Out-Null

$env:CGO_ENABLED = '0'

& go build -trimpath -o build\hashtool.exe .\cmd\hashtool
Assert-NativeSuccess 'CLI build'
& go build -trimpath -ldflags '-H=windowsgui' -o build\hashtool-gui.exe .\cmd\hashtool-gui
Assert-NativeSuccess 'GUI build'

if ($SkipShell) {
    Write-Host 'Built build\hashtool.exe and build\hashtool-gui.exe.'
    exit 0
}

$vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
if (-not (Test-Path $vswhere)) {
    throw 'Visual Studio Build Tools were not found (vswhere.exe is missing). Install the MSVC x64 C++ workload and the Windows SDK.'
}
$vsPath = (& $vswhere -latest -products * -property installationPath | Select-Object -First 1)
if (-not $vsPath) {
    throw 'No Visual Studio installation was found by vswhere.'
}
$vcvars = Join-Path $vsPath 'VC\Auxiliary\Build\vcvars64.bat'
if (-not (Test-Path $vcvars)) {
    throw "vcvars64.bat was not found under '$vsPath'. Install the MSVC x64 C++ workload and the Windows SDK."
}

$batchPath = Join-Path $root 'build\build-shell.cmd'
$batch = @"
@echo off
call "$vcvars" >nul
if errorlevel 1 exit /b 1
cl /nologo /std:c++17 /EHsc /O2 /MT /DUNICODE /D_UNICODE /LD /Fo:build\HashToolShell.obj shell\windows\HashToolShell.cpp /link /OUT:build\HashToolShell.dll /IMPLIB:build\HashToolShell.lib /DEF:shell\windows\HashToolShell.def ole32.lib shell32.lib uuid.lib user32.lib advapi32.lib
exit /b %errorlevel%
"@
Set-Content -Path $batchPath -Value $batch -Encoding ASCII

& cmd.exe /d /c $batchPath
Assert-NativeSuccess 'Native shell extension build'

Write-Host 'Built:'
Write-Host '  build\hashtool.exe'
Write-Host '  build\hashtool-gui.exe'
Write-Host '  build\HashToolShell.dll'

