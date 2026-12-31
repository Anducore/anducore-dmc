# Gera o manifesto estático de atualizações do servidor (server-updates.json)
# a partir dos artefatos versionados em dist/ e o publica no branch gh-pages,
# servido por GitHub Pages em https://<org>.github.io/<repo>/updates/server-updates.json.
#
# Pré-requisitos: artefatos gerados por build-windows-installers.ps1 e chave de
# assinatura Ed25519 de release (a mesma usada para assinar pacotes de update).
#
# Uso:
#   .\tools\release\publish-update-manifest.ps1 -Version 1.0.0 [-Push]
param(
    [Parameter(Position = 0)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]$Version = "",

    [Parameter(Position = 1)]
    [string]$SigningKeyPath = (Join-Path $env:LOCALAPPDATA "Anducore\DMC\release-signing-key.json"),

    # URL base onde os binários ficam hospedados. O padrão aponta para o asset
    # da GitHub Release da versão; os nomes de arquivo precisam coincidir.
    [Parameter(Position = 2)]
    [string]$DownloadBase = "",

    [string]$ContractVersion = "",
    [string]$ContractUrl = "",
    [string]$PagesBranch = "gh-pages",
    [string]$ManifestPath = "updates/server-updates.json",
    [switch]$Push
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
Set-Location $RepoRoot

$distRoot = Join-Path $RepoRoot "dist"
if (-not (Test-Path $distRoot)) {
    throw "Diretório dist não encontrado. Gere os instaladores antes de publicar o manifesto."
}

if ($Version -eq "") {
    $candidates = Get-ChildItem $distRoot -File -Filter "Anducore-DMC-Server-*-x64.msi" | Where-Object {
        $_.Name -match '^Anducore-DMC-Server-(\d+\.\d+\.\d+)-x64\.msi$'
    }
    if (-not $candidates -or $candidates.Count -eq 0) {
        throw "Nenhum MSI de servidor versionado encontrado em dist."
    }
    $latest = $candidates | Sort-Object { [version]([regex]::Match($_.Name, '^Anducore-DMC-Server-(\d+\.\d+\.\d+)-x64\.msi$').Groups[1].Value) } -Descending | Select-Object -First 1
    $Version = [regex]::Match($latest.Name, '^Anducore-DMC-Server-(\d+\.\d+\.\d+)-x64\.msi$').Groups[1].Value
}

if ($DownloadBase -eq "") {
    $DownloadBase = "https://github.com/Superard/anducore-dmc/releases/download/v$Version"
}

# Vinculação contratual: a versão do EULA associada ao artefato é sempre uma
# versão registrada e vigente/substituída em contracts/legal/index.json.
$legalIndexPath = Join-Path $RepoRoot "contracts/legal/index.json"
$eulaIndex = (Get-Content $legalIndexPath -Raw | ConvertFrom-Json).contracts.eula
if ($null -eq $eulaIndex) {
    throw "Contrato 'eula' não encontrado em $legalIndexPath"
}
if ($ContractVersion -eq "") {
    $ContractVersion = [string]$eulaIndex.current
}
if ($ContractVersion -ne "") {
    $contractEntry = $eulaIndex.versions | Where-Object { $_.version -eq $ContractVersion } | Select-Object -First 1
    if ($null -eq $contractEntry) {
        throw "contract_version '$ContractVersion' não registrada em $legalIndexPath"
    }
    if ($contractEntry.status -eq "draft") {
        throw "contract_version '$ContractVersion' ainda é minuta (draft) e não pode ser vinculada a artefatos"
    }
    if ($ContractUrl -eq "") {
        throw "contract_version '$ContractVersion' exige -ContractUrl: o servidor rejeita metadados com versão contratual e sem URL ('URL contratual inválida nos metadados de atualização'). Aponte para a página do contrato no GitHub Pages, ex.: https://superard.github.io/anducore-dmc/legal/eula-$ContractVersion.html#/contrato/v/$ContractVersion"
    }
}

$serverMsi = Join-Path $distRoot "Anducore-DMC-Server-$Version-x64.msi"
$linuxDistRoot = Join-Path $distRoot (Join-Path "linux" $Version)
$serverDebAmd64 = Join-Path $linuxDistRoot "dmc-server_${Version}_amd64.deb"
$serverDebArm64 = Join-Path $linuxDistRoot "dmc-server_${Version}_arm64.deb"

$artifactSpecs = @()
foreach ($artifactPath in @($serverMsi, $serverDebAmd64, $serverDebArm64)) {
    if (-not (Test-Path $artifactPath)) {
        throw "Artefato de servidor não encontrado: $artifactPath"
    }
}
$artifactSpecs += "file=$serverMsi,os=windows,arch=x64,version=$Version"
$artifactSpecs += "file=$serverDebAmd64,os=linux,arch=amd64,version=$Version"
$artifactSpecs += "file=$serverDebArm64,os=linux,arch=arm64,version=$Version"

if (-not (Test-Path $SigningKeyPath)) {
    throw "Chave de assinatura não encontrada em $SigningKeyPath. Gere os instaladores primeiro ou informe -SigningKeyPath."
}

# Prepara um worktree do branch gh-pages para receber o manifesto.
$pagesWorktree = Join-Path ([System.IO.Path]::GetTempPath()) ("dmc-gh-pages-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
$branchExists = $false
git show-ref --verify --quiet "refs/remotes/origin/$PagesBranch"
if ($LASTEXITCODE -eq 0) { $branchExists = $true }
git show-ref --verify --quiet "refs/heads/$PagesBranch"
if ($LASTEXITCODE -eq 0) { $branchExists = $true }

if ($branchExists) {
    git worktree add $pagesWorktree $PagesBranch | Out-Null
} else {
    git worktree add --orphan -b $PagesBranch $pagesWorktree | Out-Null
}

try {
    $manifestTarget = Join-Path $pagesWorktree $ManifestPath
    New-Item -ItemType Directory -Force -Path (Split-Path $manifestTarget -Parent) | Out-Null

    $catalogArgs = @(
        "run", ".\tools\release\cmd\dmc-update-catalog",
        "-key", $SigningKeyPath,
        "-merge",
        "-download-base", $DownloadBase,
        "-out", $manifestTarget
    )
    if ($ContractVersion -ne "") { $catalogArgs += @("-contract-version", $ContractVersion) }
    if ($ContractUrl -ne "") { $catalogArgs += @("-contract-url", $ContractUrl) }
    foreach ($spec in $artifactSpecs) { $catalogArgs += @("-artifact", $spec) }

    & go @catalogArgs
    if ($LASTEXITCODE -ne 0) { throw "dmc-update-catalog falhou com código $LASTEXITCODE" }

    git -C $pagesWorktree add $ManifestPath
    git -C $pagesWorktree diff --cached --quiet
    if ($LASTEXITCODE -eq 0) {
        Write-Host "Manifesto já está atualizado em $PagesBranch."
    } else {
        git -C $pagesWorktree commit -m "updates: manifesto de atualizações do servidor v$Version" | Out-Null
        Write-Host "Manifesto commitado em $PagesBranch."
    }

    if ($Push) {
        git -C $pagesWorktree push origin $PagesBranch
        if ($LASTEXITCODE -ne 0) { throw "push do branch $PagesBranch falhou" }
        Write-Host "Manifesto publicado em $PagesBranch (GitHub Pages)."
    } else {
        Write-Host "Execução local concluída. Revise $manifestTarget e execute com -Push para publicar."
    }
} finally {
    git worktree remove $pagesWorktree --force 2>$null | Out-Null
}
