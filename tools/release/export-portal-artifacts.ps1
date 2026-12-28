param(
    [Parameter(Position = 0)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]$Version = "",

    [Parameter(Position = 1)]
    [string]$OutputRoot = "",

    # Versão contratual do EULA vinculada aos artefatos exportados. Por padrão
    # usa a versão vigente ("current") de contracts/legal/index.json; artefatos
    # nunca devem ser vinculados a uma versão em minuta (draft).
    [Parameter(Position = 2)]
    [string]$ContractVersion = ""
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
# Sabor legado NT 6.x (ADR 0007): exportado quando produzido pelo build;
# ausente em builds com -SkipLegacyAgent ou sem o SDK Go 1.20.
$agentLegacyMsi = Join-Path $distRoot "Anducore-DMC-Agent-$Version-x64-legacy.msi"
$linuxDistRoot = Join-Path $distRoot (Join-Path "linux" $Version)
$agentDebAmd64 = Join-Path $linuxDistRoot "dmc-agent_${Version}_amd64.deb"
$agentDebArm64 = Join-Path $linuxDistRoot "dmc-agent_${Version}_arm64.deb"
$serverDebAmd64 = Join-Path $linuxDistRoot "dmc-server_${Version}_amd64.deb"
$serverDebArm64 = Join-Path $linuxDistRoot "dmc-server_${Version}_arm64.deb"
foreach ($artifactPath in @($serverMsi, $agentMsi, $agentDebAmd64, $agentDebArm64, $serverDebAmd64, $serverDebArm64)) {
    if (-not (Test-Path $artifactPath)) {
        throw "Artefato obrigatório não encontrado: $artifactPath"
    }
}

# Vinculação contratual: a versão do EULA associada ao artefato é sempre uma
# versão registrada e vigente/substituída em contracts/legal/index.json —
# minutas (draft) jamais aparecem em instaladores ou avisos de atualização.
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
        [string]$SourcePath,
        [string]$OS,
        [string]$Arch,
        [string]$Extension,
        [string]$ContentType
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
    $artifactId = "$Product-$OS-$Arch-$versionId"
    $storedFileName = "$artifactId.$Extension"
    $targetPath = Join-Path $filesRoot $storedFileName
    Copy-Item $SourcePath $targetPath -Force
    $item = Get-Item $targetPath

    $entry = [ordered]@{
        id           = $artifactId
        product      = $Product
        name         = $DisplayName
        description  = $Description
        version      = $Version
        os           = $OS
        arch         = $Arch
        channel      = "stable"
        file         = "files/$storedFileName"
        file_name    = $fileName
        content_type = $ContentType
        size_bytes   = $item.Length
        sha256       = $sha256
        released_at  = $item.LastWriteTimeUtc.ToString("o")
    }
    if ($ContractVersion -ne "") {
        $entry["contract_version"] = $ContractVersion
    }
    return $entry
}

function Get-ValidatedServerUpdateSignature {
    param(
        [string]$ManifestPath,
        [string]$PackagePath,
        [string]$ExpectedOS,
        [string]$ExpectedArch
    )

    if (-not (Test-Path $ManifestPath)) {
        throw "Manifesto assinado de atualização do servidor não encontrado: $ManifestPath. Gere os instaladores com tools/build-windows-installers.ps1."
    }
    $updateManifest = Get-Content $ManifestPath -Raw | ConvertFrom-Json
    $packageName = Split-Path $PackagePath -Leaf
    $packageSha256 = (Get-FileHash $PackagePath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($updateManifest.schema -ne "dmc.server.update/v1" -or
        $updateManifest.version -ne $Version -or
        $updateManifest.os_type -ne $ExpectedOS -or
        $updateManifest.arch -ne $ExpectedArch -or
        $updateManifest.file_name -ne $packageName -or
        [int64]$updateManifest.size_bytes -ne (Get-Item $PackagePath).Length -or
        $updateManifest.sha256 -ne $packageSha256 -or
        [string]::IsNullOrWhiteSpace($updateManifest.signature)) {
        throw "Manifesto assinado de atualização do servidor inválido ou divergente do pacote exportado: $ManifestPath"
    }
    return [string]$updateManifest.signature
}

$serverArtifact = New-PortalArtifact -Product "server" -DisplayName "Servidor DMC Windows" -Description "Instalador do servidor self-hosted, incluindo console administrativo, serviço do sistema e pacotes de atualização compatíveis de agentes Windows e Linux." -SourcePath $serverMsi -OS "windows" -Arch "x64" -Extension "msi" -ContentType "application/x-msi"
$serverArtifact["update_signature"] = Get-ValidatedServerUpdateSignature -ManifestPath "$serverMsi.update.json" -PackagePath $serverMsi -ExpectedOS "windows" -ExpectedArch "x64"

$serverDebAmd64Artifact = New-PortalArtifact -Product "server" -DisplayName "Servidor DMC Linux (amd64)" -Description "Pacote DEB do servidor self-hosted com console administrativo, serviço systemd, usuário dedicado, pacotes compatíveis de agentes e atualização assistida assinada após confirmação do administrador." -SourcePath $serverDebAmd64 -OS "linux" -Arch "amd64" -Extension "deb" -ContentType "application/vnd.debian.binary-package"
$serverDebAmd64Artifact["update_signature"] = Get-ValidatedServerUpdateSignature -ManifestPath "$serverDebAmd64.update.json" -PackagePath $serverDebAmd64 -ExpectedOS "linux" -ExpectedArch "amd64"

$serverDebArm64Artifact = New-PortalArtifact -Product "server" -DisplayName "Servidor DMC Linux (arm64)" -Description "Pacote DEB do servidor self-hosted com console administrativo, serviço systemd, usuário dedicado, pacotes compatíveis de agentes e atualização assistida assinada após confirmação do administrador." -SourcePath $serverDebArm64 -OS "linux" -Arch "arm64" -Extension "deb" -ContentType "application/vnd.debian.binary-package"
$serverDebArm64Artifact["update_signature"] = Get-ValidatedServerUpdateSignature -ManifestPath "$serverDebArm64.update.json" -PackagePath $serverDebArm64 -ExpectedOS "linux" -ExpectedArch "arm64"

$artifacts = @(
    $serverArtifact
    $serverDebAmd64Artifact
    $serverDebArm64Artifact
    New-PortalArtifact -Product "agent" -DisplayName "Agente Windows" -Description "Agente para estações e servidores Windows, com suporte a instalação interativa, silenciosa e autorregistro pendente de aprovação." -SourcePath $agentMsi -OS "windows" -Arch "x64" -Extension "msi" -ContentType "application/x-msi"
    New-PortalArtifact -Product "agent" -DisplayName "Agente Linux (amd64)" -Description "Pacote DEB do agente para servidores e estações Linux amd64, com serviço systemd, autorregistro por configuração, terminal PTY, inventário, monitoramento e atualização remota assinada." -SourcePath $agentDebAmd64 -OS "linux" -Arch "amd64" -Extension "deb" -ContentType "application/vnd.debian.binary-package"
    New-PortalArtifact -Product "agent" -DisplayName "Agente Linux (arm64)" -Description "Pacote DEB do agente para servidores e estações Linux arm64, com serviço systemd, autorregistro por configuração, terminal PTY, inventário, monitoramento e atualização remota assinada." -SourcePath $agentDebArm64 -OS "linux" -Arch "arm64" -Extension "deb" -ContentType "application/vnd.debian.binary-package"
)

if (Test-Path $agentLegacyMsi) {
    $artifacts += New-PortalArtifact -Product "agent" -DisplayName "Agente Windows legado (NT 6.x)" -Description "Sabor legado do agente para Windows Server 2012 R2, Windows 7 e 8.1, compilado com toolchain Go 1.20. Conjunto de recursos reduzido (sem terminal remoto); use apenas em sistemas anteriores ao Windows 10/Server 2016." -SourcePath $agentLegacyMsi -OS "windows" -Arch "x64-legacy" -Extension "msi" -ContentType "application/x-msi"
}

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
