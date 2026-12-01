$ErrorActionPreference = "Stop"

$winlibs = Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages\BrechtSanders.WinLibs.POSIX.UCRT_*\mingw64\bin" -Directory -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $winlibs) {
    throw "WinLibs MinGW not found. Install with: winget install --id BrechtSanders.WinLibs.POSIX.UCRT --exact"
}

$env:PATH = "$($winlibs.FullName);$env:PATH"
Write-Host "Using MinGW: $($winlibs.FullName)"

cargo test
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

cargo build --release
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Built engine\target\release\imat-engine.exe"
