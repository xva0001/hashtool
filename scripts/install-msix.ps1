[CmdletBinding()]
param(
    [string]$MsixPath,
    [string]$CertPath
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
if (-not $MsixPath) { $MsixPath = Join-Path $root 'build\HashTool_1.0.0.0_x64.msix' }
if (-not $CertPath) { $CertPath = Join-Path $root 'build\HashTool-signing.cer' }

$principal = New-Object Security.Principal.WindowsPrincipal(
    [Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Run this script from an elevated PowerShell session. Trusting the self-signed certificate requires local administrator rights.'
}
if (-not (Test-Path -LiteralPath $MsixPath)) {
    throw "MSIX package not found: $MsixPath"
}
if (-not (Test-Path -LiteralPath $CertPath)) {
    throw "Signing certificate not found: $CertPath"
}

Import-Certificate -FilePath $CertPath -CertStoreLocation 'Cert:\LocalMachine\TrustedPeople' | Out-Null
Add-AppxPackage -Path $MsixPath

Write-Host 'HashTool MSIX installed.'
Write-Host 'Right-click a file or folder, choose "Show more options", then use the HashTool submenu.'
Write-Host 'The GUI is also available from the Start menu.'

