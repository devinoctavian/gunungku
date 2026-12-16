$ErrorActionPreference = "Stop"

$goCmd = Get-Command go -ErrorAction SilentlyContinue
if ($goCmd) {
    $go = $goCmd.Source
} elseif (Test-Path "C:\Program Files\Go\bin\go.exe") {
    $go = "C:\Program Files\Go\bin\go.exe"
} else {
    Write-Error "Go binary not found on PATH or at C:\Program Files\Go\bin\go.exe"
    exit 1
}

Write-Host "==> Running go vet ./..."
& $go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> Running go test -p 1 -count=1 -v ./..."
& $go test -p 1 -count=1 -v ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> Cross-compiling Linux amd64 binaries into bin/"
if (-not (Test-Path "bin")) { New-Item -ItemType Directory -Path "bin" | Out-Null }
$prevGOOS = $env:GOOS
$prevGOARCH = $env:GOARCH
try {
    $env:GOOS = "linux"
    $env:GOARCH = "amd64"
    & $go build -o bin/gunungku-linux ./cmd/server
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    & $go build -o bin/loadtest-linux ./cmd/loadtest
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    $env:GOOS = $prevGOOS
    $env:GOARCH = $prevGOARCH
}

Write-Host "==> Checking Unix LF line endings on deployment files"
$lfFiles = @(
    "scripts/aws-deploy-wizard.sh",
    "deploy/aws/gunungku.service",
    "deploy/aws/mariadb-gunungku.cnf",
    ".github/workflows/ci.yml"
)
foreach ($relPath in $lfFiles) {
    $bytes = [System.IO.File]::ReadAllBytes((Resolve-Path $relPath))
    if ($bytes -contains 13) {
        Write-Error "$relPath contains CR (CRLF) bytes; expected Unix LF."
        exit 1
    }
}

Write-Host "ALL CHECKS PASSED"
