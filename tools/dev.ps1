param(
    [Parameter(Position = 0)]
    [ValidateSet("fmt", "tidy", "sqlc", "vet", "test", "build", "run", "check", "installer")]
    [string]$Task = "check",

    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$CommandArgs = @()
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $RepoRoot

function Resolve-Go {
    $command = Get-Command go -ErrorAction SilentlyContinue
    if ($command) {
        return $command.Source
    }
    $candidate = "C:\Program Files\Go\bin\go.exe"
    if (Test-Path $candidate) {
        return $candidate
    }
    throw "Go não encontrado. Instale Go ou adicione go.exe ao PATH."
}

function Resolve-Sqlc {
    $command = Get-Command sqlc -ErrorAction SilentlyContinue
    if ($command) {
        return $command.Source
    }
    $candidate = Join-Path $env:USERPROFILE "go\bin\sqlc.exe"
    if (Test-Path $candidate) {
        return $candidate
    }
    throw "sqlc não encontrado. Instale com: go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1"
}

function Invoke-Checked {
    param(
        [string]$Executable,
        [string[]]$Arguments
    )
    & $Executable @Arguments
    if ($LASTEXITCODE -ne 0) {
        exit $LASTEXITCODE
    }
}

$GoExe = Resolve-Go

switch ($Task) {
    "fmt" {
        $GoFmtExe = Join-Path (Split-Path -Parent $GoExe) "gofmt.exe"
        $files = Get-ChildItem apps, agents, packages -Recurse -Filter *.go | ForEach-Object { $_.FullName }
        if ($files.Count -gt 0) {
            Invoke-Checked $GoFmtExe (@("-w") + $files)
        }
    }
    "tidy" {
        Invoke-Checked $GoExe @("mod", "tidy")
    }
    "sqlc" {
        $SqlcExe = Resolve-Sqlc
        Invoke-Checked $SqlcExe @("generate", "-f", "sqlc.yaml")
    }
    "vet" {
        Invoke-Checked $GoExe @("vet", "./...")
    }
    "test" {
        Invoke-Checked $GoExe @("test", "./...")
    }
    "build" {
        New-Item -ItemType Directory -Force -Path dist | Out-Null
        Invoke-Checked $GoExe @("build", "-o", "dist/dmc-server.exe", "./apps/dmc-server/cmd/dmc-server")
        Invoke-Checked $GoExe @("build", "-o", "dist/dmc-agent.exe", "./agents/windows/cmd/dmc-agent")
    }
    "run" {
        Invoke-Checked $GoExe (@("run", "./apps/dmc-server/cmd/dmc-server") + $CommandArgs)
    }
    "installer" {
        $script = Join-Path $RepoRoot "tools\build-windows-installers.ps1"
        Invoke-Checked "powershell" (@("-ExecutionPolicy", "Bypass", "-File", $script) + $CommandArgs)
    }
    "check" {
        Invoke-Checked $GoExe @("vet", "./...")
        Invoke-Checked $GoExe @("test", "./...")
        New-Item -ItemType Directory -Force -Path dist | Out-Null
        Invoke-Checked $GoExe @("build", "-o", "dist/dmc-server.exe", "./apps/dmc-server/cmd/dmc-server")
        Invoke-Checked $GoExe @("build", "-o", "dist/dmc-agent.exe", "./agents/windows/cmd/dmc-agent")
    }
}
