
# scripts/rtm.ps1
$ErrorActionPreference = "Stop"

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$RepoRoot = Split-Path -Parent $ScriptDir
$Python = Get-Command python -ErrorAction SilentlyContinue

if (-not $Python) {
    Write-Error "Python was not found. Install Python 3 and ensure it is on PATH."
    exit 1
}

Push-Location $RepoRoot
try {
    & $Python.Source "$ScriptDir\rtm.py" @args
    $ExitCode = $LASTEXITCODE
}
finally {
    Pop-Location
}

if ($null -eq $ExitCode) {
    $ExitCode = 1
}

exit $ExitCode
