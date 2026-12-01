$ErrorActionPreference = "Stop"

$go = "$env:LOCALAPPDATA\Programs\go\bin\go.exe"
if (-not (Test-Path $go)) {
    $cmd = Get-Command go -ErrorAction SilentlyContinue
    if ($cmd) { $go = $cmd.Path }
}
if (-not $go -or -not (Test-Path $go)) {
    throw "Go 1.24+ not found. Install it or set LOCALAPPDATA\Programs\go\bin\go.exe."
}

Push-Location $PSScriptRoot
try {
    & $go test ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    New-Item -ItemType Directory -Force -Path bin | Out-Null
    & $go build -trimpath -o bin/isometatlas-api.exe ./cmd/isometatlas-api
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    Write-Host "Built backend\bin\isometatlas-api.exe"
}
finally {
    Pop-Location
}
