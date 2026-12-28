param(
    [Parameter(Position = 0)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]$Version = "0.0.0",

    # Chave pública Ed25519 de verificação de updates embutida no binário
    # (mesma usada pelo sabor moderno — o domínio separado vem de reportArch).
    [string]$UpdatePublicKey = "",

    # Raiz do SDK Go 1.20 (contém bin\go.exe). Padrão: ~/sdk/go1.20.14,
    # instalado via golang.org/dl/go1.20.14 — último toolchain que gera
    # binários aceitos pelo loader de NT 6.x (PE OSReq 6.1).
    [string]$Go120Root = "",

    # Saída do executável legado. Padrão: dist\dmc-agent-legacy.exe.
    [string]$OutputExe = "",

    [switch]$KeepStage
)

$ErrorActionPreference = "Stop"
$LegacyRoot = $PSScriptRoot
$RepoRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)

function Resolve-Executable {
    param([string]$Name, [string]$FallbackPath = "")
    $command = Get-Command $Name -ErrorAction SilentlyContinue
    if ($command) { return $command.Source }
    if ($FallbackPath -and (Test-Path $FallbackPath)) { return $FallbackPath }
    throw "$Name não encontrado no PATH."
}

function Invoke-Checked {
    param([string]$Executable, [string[]]$Arguments)
    $prevErrorAction = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    & $Executable @Arguments
    $nativeExit = $LASTEXITCODE
    $ErrorActionPreference = $prevErrorAction
    if ($nativeExit -ne 0) { exit $nativeExit }
}

if ($Go120Root -eq "") {
    $Go120Root = Join-Path $env:USERPROFILE "sdk\go1.20.14"
}
$GoExe = Join-Path $Go120Root "bin\go.exe"
if (-not (Test-Path $GoExe)) {
    throw "SDK Go 1.20 não encontrado em $Go120Root. Instale com: go install golang.org/dl/go1.20.14@latest; go1.20.14 download"
}
$goVersionOut = & $GoExe version
if ($goVersionOut -notmatch 'go1\.20\.') {
    throw "O executável em $GoExe reporta '$goVersionOut' — o sabor legado exige Go 1.20.x (último com PE OSReq 6.1)."
}
Write-Host "Toolchain legado: $goVersionOut"

if ($OutputExe -eq "") {
    $OutputExe = Join-Path $RepoRoot "dist\dmc-agent-legacy.exe"
}

# Estágio isolado: o fork copia somente o que o agente precisa, baixa o
# go.mod para Go 1.20 com deps pinadas e aplica patch + overlays — nada é
# escrito na árvore real do repositório.
$stage = Join-Path $RepoRoot "dist\legacy-build"
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Force -Path $stage | Out-Null

Write-Host "Preparando fork legado em $stage..."
foreach ($dir in @("agents", "contracts", "packages")) {
    Copy-Item (Join-Path $RepoRoot $dir) (Join-Path $stage $dir) -Recurse
}
Copy-Item (Join-Path $LegacyRoot "go.mod") (Join-Path $stage "go.mod")
Copy-Item (Join-Path $LegacyRoot "go.sum") (Join-Path $stage "go.sum")

Write-Host "Aplicando patches de compatibilidade..."
$patchPath = Join-Path $LegacyRoot "patches\legacy-agent.patch"
Push-Location $stage
try {
    Invoke-Checked (Resolve-Executable "git") @("apply", "--check", $patchPath)
    Invoke-Checked (Resolve-Executable "git") @("apply", $patchPath)
}
finally {
    Pop-Location
}

Write-Host "Copiando overlays de compatibilidade (shims Go 1.20)..."
Get-ChildItem (Join-Path $LegacyRoot "overlay") -Recurse -File | ForEach-Object {
    $relative = $_.FullName.Substring((Join-Path $LegacyRoot "overlay").Length + 1)
    $dest = Join-Path $stage $relative
    New-Item -ItemType Directory -Force -Path (Split-Path $dest) | Out-Null
    Copy-Item $_.FullName $dest
}

# Recurso de versão Win32: obrigatório para upgrades MSI substituírem o exe
# (mesma regra do sabor moderno).
$nums = @($Version.Split(".") | ForEach-Object { [int]$_ })
while ($nums.Count -lt 4) { $nums += 0 }
$versionInfo = @{
    FixedFileInfo = @{
        FileVersion    = @{ Major = $nums[0]; Minor = $nums[1]; Patch = $nums[2]; Build = $nums[3] }
        ProductVersion = @{ Major = $nums[0]; Minor = $nums[1]; Patch = $nums[2]; Build = $nums[3] }
        FileFlagsMask  = "3f"; FileFlags = "00"; FileOS = "040004"; FileType = "01"; FileSubType = "00"
    }
    StringFileInfo = @{
        CompanyName = "Anducore"; FileDescription = "Agente Device Management Center (sabor legado)"
        FileVersion = $Version; InternalName = "dmc-agent"; LegalCopyright = "Anducore"
        OriginalFilename = "dmc-agent.exe"; ProductName = "Anducore DMC Agent"; ProductVersion = $Version
    }
    VarFileInfo = @{ Translation = @{ LangID = "0416"; CharsetID = "04B0" } }
} | ConvertTo-Json -Depth 6
$agentPkg = Join-Path $stage "agents\windows\cmd\dmc-agent"
$versionInfoPath = Join-Path $agentPkg "versioninfo.build.json"
[System.IO.File]::WriteAllText($versionInfoPath, $versionInfo, [System.Text.UTF8Encoding]::new($false))
$gvi = Resolve-Executable "goversioninfo" (Join-Path $env:USERPROFILE "go\bin\goversioninfo.exe")
Invoke-Checked $gvi @("-64", "-o", (Join-Path $agentPkg "resource.syso"), $versionInfoPath)

Push-Location $stage
try {
    Write-Host "Resolvendo dependências pinadas (Go 1.20)..."
    Invoke-Checked $GoExe @("mod", "tidy")

    Write-Host "Verificação de compilação do módulo legado..."
    Invoke-Checked $GoExe @("build", "./...")

    $ldflags = "-X main.version=$Version -X main.updatePublicKey=$UpdatePublicKey -X main.reportArch=x64-legacy"
    Write-Host "Compilando agente legado $Version (reportArch=x64-legacy)..."
    Invoke-Checked $GoExe @("build", "-trimpath", "-ldflags", $ldflags, "-o", $OutputExe, ".\agents\windows\cmd\dmc-agent")
}
finally {
    Pop-Location
    Remove-Item (Join-Path $agentPkg "resource.syso") -Force -ErrorAction SilentlyContinue
    Remove-Item $versionInfoPath -Force -ErrorAction SilentlyContinue
    if (-not $KeepStage) {
        Remove-Item $stage -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if (-not (Test-Path $OutputExe)) {
    throw "build legado terminou sem produzir $OutputExe"
}
$size = (Get-Item $OutputExe).Length
Write-Host "Agente legado gerado: $OutputExe ($size bytes)"
