$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $env:GOOS = 'android'
    $env:GOARCH = 'arm64'
    $env:CGO_ENABLED = '0'
    # wlynxg/anet uses //go:linkname for Android interface discovery; Go 1.23+
    # requires this linker flag (see the anet README).
    go build -ldflags=-checklinkname=0 ./...
    if ($LASTEXITCODE -ne 0) { throw 'android build failed' }
    go -C limbo build ./...
    if ($LASTEXITCODE -ne 0) { throw 'android limbo build failed' }
    Write-Output 'Android cross-build OK (android/arm64)'
} finally {
    Pop-Location
}
