param(
    [string]$Version = "dev",
    [switch]$NoTests,
    [switch]$Arm64
)

$ErrorActionPreference = "Stop"

function Find-Go {
    $command = Get-Command go -ErrorAction SilentlyContinue
    if ($command) { return $command.Source }
    $portable = Join-Path $env:LOCALAPPDATA "Programs\go\bin\go.exe"
    if (Test-Path $portable) { return $portable }
    throw "Go 1.22+ was not found. Install Go or set it up in %LOCALAPPDATA%\Programs\go."
}

$go = Find-Go
$arch = if ($Arm64) { "arm64" } else { "amd64" }
$output = if ($Arm64) { "dist\octdl-arm64.exe" } else { "dist\octdl.exe" }

Write-Host "Using $(& $go version)"
New-Item -ItemType Directory -Force -Path dist | Out-Null

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = $arch

if (-not $NoTests) {
    Write-Host "Running tests..."
    & $go test ./...
    if ($LASTEXITCODE -ne 0) { throw "go test failed" }
}

Write-Host "Building $output..."
& $go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$Version" -o $output ./cmd/octdl
if ($LASTEXITCODE -ne 0) { throw "go build failed" }

$item = Get-Item $output
Write-Host ("Built {0} ({1:N0} bytes)" -f $item.FullName, $item.Length)