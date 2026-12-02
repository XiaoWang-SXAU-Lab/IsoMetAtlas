$ErrorActionPreference = "Stop"

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$BuildRoot = if ($env:ISOMETATLAS_BUILD_ROOT) {
    [IO.Path]::GetFullPath($env:ISOMETATLAS_BUILD_ROOT)
} else {
    Join-Path $env:LOCALAPPDATA "IsoMetAtlas-build\windows-$arch"
}
$BinDir = Join-Path $BuildRoot "bin"
New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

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

    $out = Join-Path $BinDir "isometatlas-api.exe"
    & $go build -trimpath -o $out ./cmd/isometatlas-api
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    Write-Host "Built $out"
}
finally {
    Pop-Location
}
