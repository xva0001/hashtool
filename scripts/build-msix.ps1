param(
    [switch]$SkipSign
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Find-SdkTool {
    param([string]$Name)
    $binRoot = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin'
    if (-not (Test-Path $binRoot)) {
        return $null
    }
    Get-ChildItem $binRoot -Directory |
        Where-Object { $_.Name -match '^\d+(\.\d+)+$' } |
        Sort-Object { [version]$_.Name } -Descending |
        ForEach-Object {
            $candidate = Join-Path $_.FullName "x64\$Name"
            if (Test-Path $candidate) { $candidate }
        } |
        Select-Object -First 1
}

function Assert-NativeSuccess {
    param([string]$What)
    if ($LASTEXITCODE -ne 0) {
        throw "$What failed with exit code $LASTEXITCODE"
    }
}

$required = @(
    'build\hashtool.exe',
    'build\hashtool-gui.exe',
    'build\HashToolShell.dll'
)
foreach ($relative in $required) {
    if (-not (Test-Path (Join-Path $root $relative))) {
        throw "Missing $relative. Run scripts\build.ps1 first."
    }
}

$makeappx = Find-SdkTool 'makeappx.exe'
if (-not $makeappx) {
    throw 'makeappx.exe was not found in the Windows SDK.'
}
$signtool = $null
if (-not $SkipSign) {
    $signtool = Find-SdkTool 'signtool.exe'
    if (-not $signtool) {
        throw 'signtool.exe was not found in the Windows SDK.'
    }
}

$stage = Join-Path $root 'build\msix-staging'
if (Test-Path $stage) {
    Remove-Item -Recurse -Force -LiteralPath $stage
}
New-Item -ItemType Directory -Force -Path (Join-Path $stage 'Assets') | Out-Null

Copy-Item (Join-Path $root 'build\hashtool.exe') (Join-Path $stage 'hashtool.exe')
Copy-Item (Join-Path $root 'build\hashtool-gui.exe') (Join-Path $stage 'hashtool-gui.exe')
Copy-Item (Join-Path $root 'build\HashToolShell.dll') (Join-Path $stage 'HashToolShell.dll')
Copy-Item (Join-Path $root 'packaging\msix\AppxManifest.xml') (Join-Path $stage 'AppxManifest.xml')
Copy-Item (Join-Path $root 'packaging\msix\Assets\*.png') (Join-Path $stage 'Assets')

foreach ($extra in @('README.md', 'LICENSE', 'THIRD_PARTY_NOTICES.md')) {
    $source = Join-Path $root $extra
    if (Test-Path $source) {
        Copy-Item $source (Join-Path $stage $extra)
    }
}

$msix = Join-Path $root 'build\HashTool_1.0.0.0_x64.msix'
if (Test-Path $msix) {
    Remove-Item -Force -LiteralPath $msix
}
& $makeappx pack /d $stage /p $msix
Assert-NativeSuccess 'MakeAppx'

if (-not $SkipSign) {
    [xml]$manifest = Get-Content -Raw -LiteralPath (Join-Path $root 'packaging\msix\AppxManifest.xml')
    $publisher = $manifest.Package.Identity.Publisher
    $cert = Get-ChildItem Cert:\CurrentUser\My |
        Where-Object {
            $_.Subject -eq $publisher -and
            $_.HasPrivateKey -and
            ($_.EnhancedKeyUsageList | Where-Object { $_.ObjectId -eq '1.3.6.1.5.5.7.3.3' })
        } |
        Sort-Object NotAfter -Descending |
        Select-Object -First 1

    if (-not $cert) {
        $cert = New-SelfSignedCertificate `
            -Type CodeSigningCert `
            -Subject $publisher `
            -CertStoreLocation 'Cert:\CurrentUser\My' `
            -KeyExportPolicy Exportable `
            -KeyUsage DigitalSignature `
            -FriendlyName 'HashTool Self-Signed' `
            -NotAfter (Get-Date).AddYears(3)
        Write-Host "Created a self-signed development certificate for $publisher."
    }

    $cerPath = Join-Path $root 'build\HashTool-signing.cer'
    Export-Certificate -Cert $cert -FilePath $cerPath -Force | Out-Null

    & $signtool sign /fd SHA256 /sha1 $cert.Thumbprint $msix
    Assert-NativeSuccess 'SignTool'

    Write-Host "Certificate thumbprint: $($cert.Thumbprint)"
    Write-Host "Public certificate: $cerPath"
    Write-Host 'The certificate is self-signed. Trust it on the target machine before installing the MSIX.'
}

Write-Host "MSIX: $msix"

