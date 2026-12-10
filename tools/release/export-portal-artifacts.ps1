param(
    [Parameter(Position = 0)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]$Version = "",

    [Parameter(Position = 1)]
    [string]$OutputRoot = ""
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
Set-Location $RepoRoot

$distRoot = Join-Path $RepoRoot "dist"
if (-not (Test-Path $distRoot)) {
    throw "Diretório dist não encontrado. Gere os instaladores antes de exportar artefatos do portal."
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

if ($OutputRoot -eq "") {
    $OutputRoot = Join-Path $distRoot "portal-artifacts"
}
if (-not [System.IO.Path]::IsPathRooted($OutputRoot)) {
    $OutputRoot = Join-Path $RepoRoot $OutputRoot
}

$serverMsi = Join-Path $distRoot "Anducore-DMC-Server-$Version-x64.msi"
$agentMsi = Join-Path $distRoot "Anducore-DMC-Agent-$Version-x64.msi"
foreach ($msi in @($serverMsi, $agentMsi)) {
    if (-not (Test-Path $msi)) {
        throw "Artefato obrigatório não encontrado: $msi"
    }
}

$filesRoot = Join-Path $OutputRoot "files"
New-Item -ItemType Directory -Force -Path $filesRoot | Out-Null
Get-ChildItem $filesRoot -File -ErrorAction SilentlyContinue | Remove-Item -Force
Remove-Item (Join-Path $OutputRoot "manifest.json") -Force -ErrorAction SilentlyContinue

function New-PortalArtifact {
    param(
        [string]$Product,
        [string]$DisplayName,
        [string]$Description,
        [string]$SourcePath
    )

    $fileName = Split-Path $SourcePath -Leaf
    $hashPath = "$SourcePath.sha256"
    if (Test-Path $hashPath) {
        $sha256 = ((Get-Content $hashPath -Raw).Trim() -split '\s+')[0].ToLowerInvariant()
    } else {
        $sha256 = (Get-FileHash $SourcePath -Algorithm SHA256).Hash.ToLowerInvariant()
    }
    if ($sha256 -notmatch '^[0-9a-f]{64}$') {
        throw "SHA-256 inválido para $fileName"
    }

    $versionId = $Version -replace '\.', '-'
    $artifactId = "$Product-windows-x64-$versionId"
    $storedFileName = "$artifactId.msi"
    $targetPath = Join-Path $filesRoot $storedFileName
    Copy-Item $SourcePath $targetPath -Force
    $item = Get-Item $targetPath

    [ordered]@{
        id           = $artifactId
        product      = $Product
        name         = $DisplayName
        description  = $Description
        version      = $Version
        os           = "windows"
        arch         = "x64"
        channel      = "stable"
        file         = "files/$storedFileName"
        file_name    = $fileName
        content_type = "application/x-msi"
        size_bytes   = $item.Length
        sha256       = $sha256
        released_at  = $item.LastWriteTimeUtc.ToString("o")
    }
}

$artifacts = @(
    New-PortalArtifact -Product "server" -DisplayName "Servidor DMC" -Description "Instalador do servidor self-hosted, incluindo console administrativo, serviço do sistema e pacote de atualização compatível de agentes." -SourcePath $serverMsi
    New-PortalArtifact -Product "agent" -DisplayName "Agente Windows" -Description "Agente para estações e servidores Windows, com suporte a instalação interativa, silenciosa e autorregistro pendente de aprovação." -SourcePath $agentMsi
)

$manifest = [ordered]@{
    schema_version = 1
    generated_at   = [DateTimeOffset]::UtcNow.ToString("o")
    artifacts      = $artifacts
}
$json = ($manifest | ConvertTo-Json -Depth 8) + [Environment]::NewLine
[System.IO.File]::WriteAllText((Join-Path $OutputRoot "manifest.json"), $json, [System.Text.UTF8Encoding]::new($false))

Write-Host "Manifesto de artefatos do portal gerado:"
Write-Host "  $(Join-Path $OutputRoot 'manifest.json')"
Write-Host "Versão exportada: $Version"
Write-Host "Artefatos: $($artifacts.Count)"
