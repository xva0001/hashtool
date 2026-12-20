$ErrorActionPreference = 'Stop'

Get-AppxPackage -Name 'xva.HashTool' | Remove-AppxPackage

Write-Host 'HashTool MSIX removed.'
Write-Host 'The self-signed certificate may be removed separately from LocalMachine\TrustedPeople if it is no longer needed.'

