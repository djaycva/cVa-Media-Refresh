# Builds dist\MediaRefresh.exe and, if NSIS is installed, the installer, on Windows.
#
# Needs: Go 1.22+     winget install GoLang.Go
#        NSIS 3       winget install NSIS.NSIS   (only for the installer)
#
# The icon and version info come from the committed rsrc_windows_amd64.syso.
# After changing VERSION, run build.sh (Linux/WSL) once to refresh that file.

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$version = (Get-Content VERSION -Raw).Trim()
if (-not (Test-Path secrets.go)) {
    throw "secrets.go is missing: copy secrets.go.example to secrets.go and add your Plex token and Tautulli API key."
}
New-Item -ItemType Directory -Force dist | Out-Null

$env:CGO_ENABLED = '0'; $env:GOOS = 'windows'; $env:GOARCH = 'amd64'
go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$version" -o dist\MediaRefresh.exe .
if ($LASTEXITCODE -ne 0) { throw "go build failed" }
Write-Host "Built dist\MediaRefresh.exe ($version)"

$makensis = @("${env:ProgramFiles(x86)}\NSIS\makensis.exe", "$env:ProgramFiles\NSIS\makensis.exe") |
    Where-Object { Test-Path $_ } | Select-Object -First 1
if ($makensis) {
    & $makensis /V2 "/DVERSION=$version" installer\MediaRefresh.nsi
    if ($LASTEXITCODE -ne 0) { throw "makensis failed" }
    Write-Host "Built dist\MediaRefresh-Setup-$version.exe"
} else {
    Write-Host "NSIS not found; skipped the installer."
}
