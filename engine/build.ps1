$ErrorActionPreference = "Stop"

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$BuildRoot = if ($env:ISOMETATLAS_BUILD_ROOT) {
    [IO.Path]::GetFullPath($env:ISOMETATLAS_BUILD_ROOT)
} else {
    Join-Path $env:LOCALAPPDATA "IsoMetAtlas-build\windows-$arch"
}
$TargetDir = Join-Path $BuildRoot "cargo-target"
$BinDir = Join-Path $BuildRoot "bin"
New-Item -ItemType Directory -Force -Path $TargetDir, $BinDir | Out-Null

$winlibs = Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages\BrechtSanders.WinLibs.POSIX.UCRT_*\mingw64\bin" -Directory -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $winlibs) {
    throw "WinLibs MinGW not found. Install with: winget install --id BrechtSanders.WinLibs.POSIX.UCRT --exact"
}

$env:PATH = "$($winlibs.FullName);$env:PATH"
$env:CARGO_TARGET_DIR = $TargetDir
Write-Host "Using MinGW: $($winlibs.FullName)"
Write-Host "Cargo target: $TargetDir"

Push-Location $PSScriptRoot
try {
    cargo test
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    cargo build --release
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    $built = Join-Path $TargetDir "release\imat-engine.exe"
    $stable = Join-Path $BinDir "imat-engine.exe"
    Copy-Item $built $stable -Force
    Write-Host "Built $stable"
}
finally {
    Pop-Location
}
