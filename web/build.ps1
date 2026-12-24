$ErrorActionPreference = "Stop"

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$BuildRoot = if ($env:ISOMETATLAS_BUILD_ROOT) {
    [IO.Path]::GetFullPath($env:ISOMETATLAS_BUILD_ROOT)
} else {
    Join-Path $env:LOCALAPPDATA "IsoMetAtlas-build\windows-$arch"
}
$Work = Join-Path $BuildRoot "web-src"
$Dist = Join-Path $BuildRoot "web-dist"
$ReleaseDist = Join-Path $BuildRoot "web-release-dist"
$Src = $PSScriptRoot

New-Item -ItemType Directory -Force -Path $Work | Out-Null
# Copy source without platform-specific node_modules or a previous dist. Build
# inside the platform build root, never inside the Synology-synced tree.
if (Test-Path $Work) { Remove-Item $Work -Recurse -Force }
robocopy $Src $Work /E /XD "$Src\node_modules" "$Src\dist" /NFL /NDL /NJH /NJS /NP | Out-Null
if ($LASTEXITCODE -ge 8) { throw "robocopy failed with exit code $LASTEXITCODE" }

Push-Location $Work
try {
    npm ci --no-audit --no-fund
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    npm test
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    npm run build
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}
finally {
    Pop-Location
}

if (Test-Path $Dist) { Remove-Item $Dist -Recurse -Force }
Copy-Item -Path (Join-Path $Work "dist") -Destination $Dist -Recurse
Write-Host "Built web UI (dev/demo): $Dist"

Push-Location $Work
try {
    npm run build:release
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}
finally {
    Pop-Location
}

if (Test-Path $ReleaseDist) { Remove-Item $ReleaseDist -Recurse -Force }
Copy-Item -Path (Join-Path $Work "dist") -Destination $ReleaseDist -Recurse
Write-Host "Built web UI (release, no legacy/demo): $ReleaseDist"
