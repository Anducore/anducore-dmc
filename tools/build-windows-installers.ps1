param(
    [Parameter(Position = 0)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]$Version = "0.1.0",
    [string]$ContractVersion = "",
    [switch]$SkipRustHelper,
    [switch]$SkipLegacyAgent
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $RepoRoot

function Resolve-Executable {
    param(
        [string]$Name,
        [string]$FallbackPath = ""
    )
    $command = Get-Command $Name -ErrorAction SilentlyContinue
    if ($command) {
        return $command.Source
    }
    if ($FallbackPath -and (Test-Path $FallbackPath)) {
        return $FallbackPath
    }
    throw "$Name não encontrado no PATH."
}

function Invoke-Checked {
    param(
        [string]$Executable,
        [string[]]$Arguments
    )
    $prevErrorAction = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    & $Executable @Arguments
    $nativeExit = $LASTEXITCODE
    $ErrorActionPreference = $prevErrorAction
    if ($nativeExit -ne 0) {
        exit $nativeExit
    }
}

function ConvertFrom-Base64Url {
    param([string]$Value)
    $base64 = $Value.Replace('-', '+').Replace('_', '/')
    switch ($base64.Length % 4) {
        0 { break }
        2 { $base64 += '=='; break }
        3 { $base64 += '='; break }
        default { throw "Valor base64url inválido." }
    }
    return [Convert]::FromBase64String($base64)
}

function Resolve-Wix {
    $cacheRoot = Join-Path $RepoRoot "tools\cache\wix-6.0.2"
    $wixDll = Join-Path $cacheRoot "tools\net6.0\any\wix.dll"
    if (Test-Path $wixDll) {
        return $wixDll
    }

    New-Item -ItemType Directory -Force -Path (Join-Path $RepoRoot "tools\cache") | Out-Null
    $nupkg = Join-Path $RepoRoot "tools\cache\wix.6.0.2.nupkg"
    $zip = Join-Path $RepoRoot "tools\cache\wix.6.0.2.zip"
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    Invoke-WebRequest -Uri "https://www.nuget.org/api/v2/package/wix/6.0.2" -OutFile $nupkg
    Copy-Item $nupkg $zip -Force
    Expand-Archive -Path $zip -DestinationPath $cacheRoot -Force
    Remove-Item $zip -Force
    if (-not (Test-Path $wixDll)) {
        throw "Não foi possível preparar o WiX 6.0.2."
    }
    return $wixDll
}

function Ensure-WixExtension {
    param(
        [string]$Id,
        [string]$Version
    )
    $extensionDll = Join-Path $RepoRoot ".wix\extensions\$Id\$Version\wixext6\$Id.dll"
    if (Test-Path $extensionDll) {
        return
    }

    Invoke-Checked $DotNetExe @($WixDll, "extension", "add", "$Id/$Version")
    if (-not (Test-Path $extensionDll)) {
        throw "Não foi possível preparar a extensão WiX $Id $Version."
    }
}

# Escape RTF: ASCII passa direto; acentos e símbolos viram \uN com fallback '?'.
function ConvertTo-RtfText {
    param([string]$Text)
    $sb = [System.Text.StringBuilder]::new()
    foreach ($ch in $Text.ToCharArray()) {
        $code = [int]$ch
        if ($ch -eq '\' -or $ch -eq '{' -or $ch -eq '}') {
            [void]$sb.Append('\').Append($ch)
        }
        elseif ($code -lt 128) {
            [void]$sb.Append($ch)
        }
        else {
            $signed = $code
            if ($signed -gt 32767) { $signed -= 65536 }
            [void]$sb.Append('\u').Append($signed).Append('?')
        }
    }
    return $sb.ToString()
}

# Renderiza um documento contratual de contracts/legal/*.pt-BR.json para o RTF
# exibido na tela de aceite do MSI (WixUILicenseRtf). O RTF é sempre gerado do
# JSON - a fonte de verdade - para nunca divergir do texto publicado no portal.
function New-EulaRtf {
    param(
        [string]$DocumentPath,
        [string]$OutputPath,
        [string]$ContractUrl
    )
    $doc = Get-Content $DocumentPath -Raw -Encoding UTF8 | ConvertFrom-Json
    $sb = [System.Text.StringBuilder]::new()
    [void]$sb.Append('{\rtf1\ansi\ansicpg1252\deff0{\fonttbl{\f0\fswiss\fcharset0 Segoe UI;}}\viewkind4\uc1 ')
    [void]$sb.Append('\pard\qc\b\f0\fs28 ').Append((ConvertTo-RtfText $doc.title)).Append('\b0\par' + "`n")

    $meta = "Versão contratual: $($doc.version)"
    if ($doc.effective_date) { $meta += " - vigente desde $($doc.effective_date)" }
    [void]$sb.Append('\pard\qc\i\fs18 ').Append((ConvertTo-RtfText $meta)).Append('\i0\par' + "`n")
    [void]$sb.Append('\pard\qc\i\fs18 ').Append((ConvertTo-RtfText $ContractUrl)).Append('\i0\par' + "`n")
    if ($doc.notice) {
        [void]$sb.Append('\pard\sa160\b\fs18 ').Append((ConvertTo-RtfText $doc.notice)).Append('\b0\par' + "`n")
    }

    foreach ($para in $doc.preamble) {
        [void]$sb.Append('\pard\sa120\fs20 ').Append((ConvertTo-RtfText $para)).Append('\par' + "`n")
    }
    foreach ($section in $doc.sections) {
        [void]$sb.Append('\pard\sa160\keepn\b\fs22 ').Append((ConvertTo-RtfText "$($section.number). $($section.title)")).Append('\b0\par' + "`n")
        foreach ($block in $section.blocks) {
            if ($block.type -eq 'paragraph') {
                [void]$sb.Append('\pard\sa120\fs20 ').Append((ConvertTo-RtfText $block.text)).Append('\par' + "`n")
            }
            elseif ($block.type -eq 'list') {
                $i = 0
                foreach ($item in $block.items) {
                    $i++
                    $marker = if ($block.ordered) { "$i." } else { '' }
                    [void]$sb.Append('\pard\fi-360\li720\sa60\fs20 ')
                    if ($marker -eq '') { [void]$sb.Append('\u8226? ') }
                    else { [void]$sb.Append($marker + ' ') }
                    [void]$sb.Append((ConvertTo-RtfText $item)).Append('\par' + "`n")
                }
            }
        }
    }
    [void]$sb.Append('\pard\sa200\i\fs18 ').Append((ConvertTo-RtfText "Texto integral e imutável desta versão contratual: $ContractUrl")).Append('\i0\par' + "`n")
    [void]$sb.Append('}')
    [System.IO.File]::WriteAllText($OutputPath, $sb.ToString(), [System.Text.ASCIIEncoding]::new())
}

$distRoot = Join-Path $RepoRoot "dist"
$archiveRoot = Join-Path $distRoot "versoes-anteriores"
if (Test-Path $distRoot) {
    $oldArtifacts = Get-ChildItem $distRoot -File | Where-Object {
        $_.Name -match '^Anducore-DMC-.*\.(msi|wixpdb)$' -or $_.Name -match '^Anducore-DMC-.*\.msi\.(sha256|update\.json)$'
    }
    if ($oldArtifacts.Count -gt 0) {
        New-Item -ItemType Directory -Force -Path $archiveRoot | Out-Null
        foreach ($artifact in $oldArtifacts) {
            Move-Item $artifact.FullName (Join-Path $archiveRoot $artifact.Name) -Force
        }
        Write-Host "Instaladores anteriores movidos para $archiveRoot"
    }
}

$GoExe = Resolve-Executable "go" "C:\Program Files\Go\bin\go.exe"
$NpmExe = Resolve-Executable "npm.cmd"
$DotNetExe = Resolve-Executable "dotnet" "C:\Program Files\dotnet\dotnet.exe"
$WixDll = Resolve-Wix
Ensure-WixExtension "WixToolset.UI.wixext" "6.0.2"
Ensure-WixExtension "WixToolset.Util.wixext" "6.0.2"

$SigningKeyPath = Join-Path $env:LOCALAPPDATA "Anducore\DMC\release-signing-key.json"
Write-Host "Preparando chave Ed25519 local de assinatura de atualizações..."
$signingKeyOutput = & $GoExe run .\tools\signing\cmd\dmc-update-sign -key $SigningKeyPath -ensure-key
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}
$UpdatePublicKey = ($signingKeyOutput | Select-Object -Last 1).ToString().Trim()
if ($UpdatePublicKey -eq "") {
    throw "Não foi possível obter a chave pública de assinatura de atualizações."
}

if ($env:DMC_BUILD_LICENSE_PUBLIC_KEY) {
    $LicensePublicKey = $env:DMC_BUILD_LICENSE_PUBLIC_KEY.Trim()
}
else {
    $LicensePublicKeyPath = Join-Path $RepoRoot "tools\signing\license-portal-production-public-key.txt"
    if (-not (Test-Path $LicensePublicKeyPath)) {
        throw "Arquivo da chave pública operacional de licenciamento não encontrado: $LicensePublicKeyPath"
    }
    $LicensePublicKey = (Get-Content $LicensePublicKeyPath -Raw).Trim()
}
try {
    $licensePublicKeyBytes = ConvertFrom-Base64Url $LicensePublicKey
}
catch {
    throw "Chave pública de licenciamento do build não é base64url válido."
}
if ($licensePublicKeyBytes.Length -ne 32) {
    throw "Chave pública de licenciamento do build deve ter 32 bytes Ed25519."
}

# Vinculação contratual: resolve a versão do EULA exibida na tela de aceite do
# MSI e embutida no binário do servidor (-X main.contractVersion). A fonte é
# contracts/legal/index.json - minutas (draft) jamais entram em instaladores.
$legalIndexPath = Join-Path $RepoRoot "contracts\legal\index.json"
$eulaIndex = (Get-Content $legalIndexPath -Raw | ConvertFrom-Json).contracts.eula
if ($null -eq $eulaIndex) {
    throw "Contrato 'eula' não encontrado em $legalIndexPath"
}
if ($ContractVersion -eq "") {
    $ContractVersion = [string]$eulaIndex.current
}
$EulaRtfPath = Join-Path $RepoRoot "packaging\windows\server-installation-notes.rtf"
$ContractUrl = ""
if ($ContractVersion -ne "") {
    $contractEntry = $eulaIndex.versions | Where-Object { $_.version -eq $ContractVersion } | Select-Object -First 1
    if ($null -eq $contractEntry) {
        throw "contract_version '$ContractVersion' não registrada em $legalIndexPath"
    }
    if ($contractEntry.status -eq "draft") {
        throw "contract_version '$ContractVersion' ainda é minuta (draft) e não pode ser exibida em instaladores"
    }
    $eulaDocPath = Join-Path $RepoRoot "contracts\legal\eula-$ContractVersion.pt-BR.json"
    if (-not (Test-Path $eulaDocPath)) {
        throw "Documento contratual não encontrado: $eulaDocPath"
    }
    $ContractUrl = "https://portal.anducore.com/#/$($eulaIndex.route)/v/$ContractVersion"
    # O RTF não pode ficar em dist\packaging: esse diretório é recriado do
    # zero mais adiante no build (Remove-Item -Recurse), o que apagaria o
    # documento renderizado antes da compilação do MSI do servidor.
    $eulaOutDir = Join-Path $RepoRoot "dist\eula"
    New-Item -ItemType Directory -Force -Path $eulaOutDir | Out-Null
    $EulaRtfPath = Join-Path $eulaOutDir "eula-$ContractVersion.pt-BR.rtf"
    New-EulaRtf -DocumentPath $eulaDocPath -OutputPath $EulaRtfPath -ContractUrl $ContractUrl
    Write-Host "EULA $ContractVersion renderizado para o instalador: $EulaRtfPath"
}
else {
    Write-Host "Nenhuma versão contratual vigente em contracts/legal/index.json; o MSI exibe as notas de instalação."
}

Write-Host "Compilando pacotes DEB Linux amd64/arm64 versão $Version..."
$GitBashCandidates = @(
    "C:\Program Files\Git\bin\bash.exe",
    "C:\Program Files\Git\usr\bin\bash.exe"
)
$BashExe = $GitBashCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $BashExe) {
    throw "Git Bash não encontrado. Instale Git for Windows; o bash do WSL não recebe o toolchain Go Windows correto para o empacotamento DEB."
}
$hadDmcUpdatePublicKey = Test-Path Env:DMC_UPDATE_PUBLIC_KEY
$previousDmcUpdatePublicKey = $env:DMC_UPDATE_PUBLIC_KEY
$env:DMC_UPDATE_PUBLIC_KEY = $UpdatePublicKey
try {
    Invoke-Checked $BashExe @("agents/linux/packaging/build-deb.sh", $Version, "amd64")
    Invoke-Checked $BashExe @("agents/linux/packaging/build-deb.sh", $Version, "arm64")
}
finally {
    if ($hadDmcUpdatePublicKey) {
        $env:DMC_UPDATE_PUBLIC_KEY = $previousDmcUpdatePublicKey
    }
    else {
        Remove-Item Env:DMC_UPDATE_PUBLIC_KEY -ErrorAction SilentlyContinue
    }
}

Write-Host "Compilando interface administrativa..."
Invoke-Checked $NpmExe @("run", "build:admin")

# Helper nativo H.264 (Rust/Media Foundation) - a cadeia de build esta
# documentada em tools/rust-mingw-toolchain/README.md e no ADR 0004. O build
# exige zig + shims + CRT msys2 na maquina; -SkipRustHelper preserva o fluxo
# antigo para builds de emergencia sem streaming H.264.
$helperExe = Join-Path $env:USERPROFILE "rust-target\stream-h264\x86_64-pc-windows-gnu\release\dmc-stream-h264.exe"
$audioHelperExe = Join-Path $env:USERPROFILE "rust-target\stream-h264\x86_64-pc-windows-gnu\release\dmc-stream-audio.exe"
if (-not $SkipRustHelper) {
    Write-Host "Compilando helper nativo H.264 (Rust)..."
    $gccwrap = Join-Path $env:USERPROFILE "gccwrap"
    $dllshim = Join-Path $env:USERPROFILE "dlltool-shim"
    $cargoBin = Join-Path $env:USERPROFILE ".cargo\bin"
    $env:PATH = "$gccwrap;$dllshim;$cargoBin;$env:PATH"
    $env:RUSTFLAGS = "-C linker=x86_64-w64-mingw32-gcc -C link-self-contained=no"
    $env:CARGO_TARGET_DIR = Join-Path $env:USERPROFILE "rust-target\stream-h264"
    Push-Location (Join-Path $RepoRoot "agents\windows\stream-h264")
    try {
        Invoke-Checked "cargo" @("build", "--release", "--target", "x86_64-pc-windows-gnu")
    }
    finally {
        Pop-Location
    }
    if (-not (Test-Path $helperExe)) {
        throw "helper H.264 nao encontrado apos o build: $helperExe"
    }
    if (-not (Test-Path $audioHelperExe)) {
        throw "helper de audio nao encontrado apos o build: $audioHelperExe"
    }
}

Write-Host "Compilando servidor e agente Windows versão $Version..."
New-Item -ItemType Directory -Force -Path dist | Out-Null

# Recurso de versão Win32 embutido - obrigatório para que o MSI substitua os
# binários em upgrades (arquivos sem versão caem na regra ambígua de "modificado
# pelo usuário" e nunca são substituídos; ver docs/decisions/problemas-e-solucoes.md).
function Write-VersionResource {
    param(
        [string]$PackageDir,
        [string]$OriginalFilename,
        [string]$ProductName,
        [string]$FileDescription
    )
    $nums = @($Version.Split(".") | ForEach-Object { [int]$_ })
    while ($nums.Count -lt 4) { $nums += 0 }
    $json = @{
        FixedFileInfo = @{
            FileVersion    = @{ Major = $nums[0]; Minor = $nums[1]; Patch = $nums[2]; Build = $nums[3] }
            ProductVersion = @{ Major = $nums[0]; Minor = $nums[1]; Patch = $nums[2]; Build = $nums[3] }
            FileFlagsMask  = "3f"
            FileFlags      = "00"
            FileOS         = "040004"
            FileType       = "01"
            FileSubType    = "00"
        }
        StringFileInfo = @{
            CompanyName      = "Anducore"
            FileDescription  = $FileDescription
            FileVersion      = $Version
            InternalName     = [System.IO.Path]::GetFileNameWithoutExtension($OriginalFilename)
            LegalCopyright   = "Anducore"
            OriginalFilename = $OriginalFilename
            ProductName      = $ProductName
            ProductVersion   = $Version
        }
        VarFileInfo = @{
            Translation = @{ LangID = "0416"; CharsetID = "04B0" }
        }
    } | ConvertTo-Json -Depth 6
    $jsonPath = Join-Path $PackageDir "versioninfo.build.json"
    [System.IO.File]::WriteAllText($jsonPath, $json, [System.Text.UTF8Encoding]::new($false))
    $gvi = Resolve-Executable "goversioninfo" (Join-Path $env:USERPROFILE "go\bin\goversioninfo.exe")
    Invoke-Checked $gvi @("-64", "-o", (Join-Path $PackageDir "resource.syso"), $jsonPath)
}

$serverPackageDir = Join-Path $RepoRoot "apps\dmc-server\cmd\dmc-server"
$agentPackageDir = Join-Path $RepoRoot "agents\windows\cmd\dmc-agent"
Write-VersionResource -PackageDir $serverPackageDir -OriginalFilename "dmc-server.exe" -ProductName "Anducore DMC Server" -FileDescription "Servidor Device Management Center"
Write-VersionResource -PackageDir $agentPackageDir -OriginalFilename "dmc-agent.exe" -ProductName "Anducore DMC Agent" -FileDescription "Agente Device Management Center"
try {
    Invoke-Checked $GoExe @("build", "-trimpath", "-ldflags", "-X main.version=$Version -X main.updatePublicKey=$UpdatePublicKey -X main.licensePublicKey=$LicensePublicKey -X main.contractVersion=$ContractVersion", "-o", "dist\dmc-server.exe", ".\apps\dmc-server\cmd\dmc-server")
    Invoke-Checked $GoExe @("build", "-trimpath", "-ldflags", "-X main.version=$Version -X main.updatePublicKey=$UpdatePublicKey", "-o", "dist\dmc-agent.exe", ".\agents\windows\cmd\dmc-agent")
}
finally {
    Remove-Item (Join-Path $serverPackageDir "resource.syso") -Force -ErrorAction SilentlyContinue
    Remove-Item (Join-Path $agentPackageDir "resource.syso") -Force -ErrorAction SilentlyContinue
    Remove-Item (Join-Path $serverPackageDir "versioninfo.build.json") -Force -ErrorAction SilentlyContinue
    Remove-Item (Join-Path $agentPackageDir "versioninfo.build.json") -Force -ErrorAction SilentlyContinue
}

$packagingRoot = Join-Path $RepoRoot "dist\packaging"
$serverPayload = Join-Path $packagingRoot "server"
$agentPayload = Join-Path $packagingRoot "agent"
if (Test-Path $packagingRoot) {
    Remove-Item $packagingRoot -Recurse -Force
}
New-Item -ItemType Directory -Force -Path (Join-Path $serverPayload "web") | Out-Null
New-Item -ItemType Directory -Force -Path $agentPayload | Out-Null

Copy-Item "dist\dmc-server.exe" $serverPayload
Copy-Item "apps\admin-web\dist\*" (Join-Path $serverPayload "web") -Recurse
Remove-Item (Join-Path $serverPayload "web\.gitkeep") -Force -ErrorAction SilentlyContinue
Copy-Item "dist\dmc-agent.exe" $agentPayload
if (-not $SkipRustHelper) {
    Copy-Item $helperExe $agentPayload
    Copy-Item $audioHelperExe $agentPayload
}

$serverConfig = [ordered]@{
    http_address   = "0.0.0.0:8080"
    database_path  = "C:/ProgramData/Anducore/DMC/Server/dmc-server.db"
    environment    = "production"
    public_url     = "http://localhost:8080"
    log_level      = "info"
    secure_cookies = $false
    web_root       = "C:/Program Files/Anducore/DMC Server/web"
    update_root    = "C:/Program Files/Anducore/DMC Server/updates"
    webrtc_udp_port = 49999
    license_portal_url = "https://portal.anducore.com"
    license_public_key = ""
    email_delivery   = "disabled"
    email_from       = "no-reply@localhost"
    smtp_host        = ""
    smtp_port        = 587
    smtp_username    = ""
    smtp_password    = ""
    smtp_password_file = ""
    smtp_tls_mode    = "starttls"
}
$configJson = ($serverConfig | ConvertTo-Json) + [Environment]::NewLine
[System.IO.File]::WriteAllText((Join-Path $serverPayload "dmc-server.json"), $configJson, [System.Text.UTF8Encoding]::new($false))

Write-Host "Gerando MSI do agente com WiX..."
$serverMsi = Join-Path $RepoRoot "dist\Anducore-DMC-Server-$Version-x64.msi"
$agentMsi = Join-Path $RepoRoot "dist\Anducore-DMC-Agent-$Version-x64.msi"
Invoke-Checked $DotNetExe @(
    $WixDll, "build", "packaging\windows\agent.wxs",
    "-arch", "x64",
    "-d", "ProductVersion=$Version",
    "-d", "AgentPayload=$agentPayload",
    "-out", $agentMsi
)

Write-Host "Assinando pacote de atualização do agente..."
$agentUpdatePayload = Join-Path $serverPayload "updates\windows\x64"
New-Item -ItemType Directory -Force -Path $agentUpdatePayload | Out-Null
Copy-Item $agentMsi $agentUpdatePayload -Force
$updatePackagePath = Join-Path $agentUpdatePayload (Split-Path $agentMsi -Leaf)
$updateManifestPath = Join-Path $agentUpdatePayload "agent-update.json"
Invoke-Checked $GoExe @(
    "run", ".\tools\signing\cmd\dmc-update-sign",
    "-key", $SigningKeyPath,
    "-package", $updatePackagePath,
    "-version", $Version,
    "-os", "windows",
    "-arch", "x64",
    "-out", $updateManifestPath
)

# Sabor legado NT 6.x (ADR 0007): binário Go 1.20 com reportArch=x64-legacy,
# domínio de atualização windows/x64-legacy separado para que agentes legados
# nunca recebam o pacote moderno. O diretório é criado sempre — o MSI do
# servidor referencia UpdatesX64LegacyFolder incondicionalmente.
$legacyUpdatePayload = Join-Path $serverPayload "updates\windows\x64-legacy"
New-Item -ItemType Directory -Force -Path $legacyUpdatePayload | Out-Null
$legacyGoExe = Join-Path $env:USERPROFILE "sdk\go1.20.14\bin\go.exe"
$legacyAgentExe = Join-Path $RepoRoot "dist\dmc-agent-legacy.exe"
$legacyBuilt = $false
if ($SkipLegacyAgent) {
    Write-Host "Sabor legado ignorado por -SkipLegacyAgent."
}
elseif (-not (Test-Path $legacyGoExe)) {
    Write-Warning "SDK Go 1.20.14 não encontrado ($legacyGoExe) — o MSI do servidor sairá sem o pacote legado e alvos NT 6.x receberão a falha explicativa do seletor. Instale via golang.org/dl/go1.20.14 para incluí-lo."
}
else {
    & (Join-Path $RepoRoot "tools\legacy\build-legacy-agent.ps1") -Version $Version -UpdatePublicKey $UpdatePublicKey -Go120Root (Split-Path -Parent (Split-Path -Parent $legacyGoExe)) -OutputExe $legacyAgentExe
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    $legacyBuilt = Test-Path $legacyAgentExe
}
if ($legacyBuilt) {
    Write-Host "Gerando MSI do agente legado com WiX..."
    $legacyAgentPayload = Join-Path $packagingRoot "agent-legacy"
    New-Item -ItemType Directory -Force -Path $legacyAgentPayload | Out-Null
    Copy-Item $legacyAgentExe (Join-Path $legacyAgentPayload "dmc-agent.exe")
    if (-not $SkipRustHelper) {
        Copy-Item $helperExe (Join-Path $legacyAgentPayload "dmc-stream-h264.exe")
        Copy-Item $audioHelperExe (Join-Path $legacyAgentPayload "dmc-stream-audio.exe")
    }
    $agentLegacyMsi = Join-Path $RepoRoot "dist\Anducore-DMC-Agent-$Version-x64-legacy.msi"
    Invoke-Checked $DotNetExe @(
        $WixDll, "build", "packaging\windows\agent-legacy.wxs",
        "-arch", "x64",
        "-d", "ProductVersion=$Version",
        "-d", "AgentPayload=$legacyAgentPayload",
        "-out", $agentLegacyMsi
    )
    Copy-Item $agentLegacyMsi $legacyUpdatePayload -Force
    $legacyUpdatePackagePath = Join-Path $legacyUpdatePayload (Split-Path $agentLegacyMsi -Leaf)
    $legacyUpdateManifestPath = Join-Path $legacyUpdatePayload "agent-update.json"
    Invoke-Checked $GoExe @(
        "run", ".\tools\signing\cmd\dmc-update-sign",
        "-key", $SigningKeyPath,
        "-package", $legacyUpdatePackagePath,
        "-version", $Version,
        "-os", "windows",
        "-arch", "x64-legacy",
        "-out", $legacyUpdateManifestPath
    )
    $legacyHash = (Get-FileHash $agentLegacyMsi -Algorithm SHA256).Hash.ToLowerInvariant()
    [System.IO.File]::WriteAllText("$agentLegacyMsi.sha256", "$legacyHash  $(Split-Path $agentLegacyMsi -Leaf)`n", [System.Text.UTF8Encoding]::new($false))
}

Write-Host "Copiando e assinando pacotes de atualização Linux..."
foreach ($linuxArch in @("amd64", "arm64")) {
    $debName = "dmc-agent_$($Version)_$linuxArch.deb"
    $debPath = Join-Path $RepoRoot "dist\linux\$Version\$debName"
    if (-not (Test-Path $debPath)) {
        throw "Pacote DEB não encontrado: $debPath"
    }
    $linuxUpdatePayload = Join-Path $serverPayload "updates\linux\$linuxArch"
    New-Item -ItemType Directory -Force -Path $linuxUpdatePayload | Out-Null
    Copy-Item $debPath $linuxUpdatePayload -Force
    $linuxUpdatePackagePath = Join-Path $linuxUpdatePayload $debName
    $linuxUpdateManifestPath = Join-Path $linuxUpdatePayload "agent-update.json"
    Invoke-Checked $GoExe @(
        "run", ".\tools\signing\cmd\dmc-update-sign",
        "-key", $SigningKeyPath,
        "-package", $linuxUpdatePackagePath,
        "-version", $Version,
        "-os", "linux",
        "-arch", $linuxArch,
        "-out", $linuxUpdateManifestPath
    )
}

Write-Host "Compilando pacotes DEB do servidor Linux amd64/arm64..."
$hadLinuxBuildUpdateKey = Test-Path Env:DMC_UPDATE_PUBLIC_KEY
$previousLinuxBuildUpdateKey = $env:DMC_UPDATE_PUBLIC_KEY
$hadLinuxBuildLicenseKey = Test-Path Env:DMC_BUILD_LICENSE_PUBLIC_KEY
$previousLinuxBuildLicenseKey = $env:DMC_BUILD_LICENSE_PUBLIC_KEY
$hadLinuxBuildContractVersion = Test-Path Env:DMC_BUILD_CONTRACT_VERSION
$previousLinuxBuildContractVersion = $env:DMC_BUILD_CONTRACT_VERSION
$env:DMC_UPDATE_PUBLIC_KEY = $UpdatePublicKey
$env:DMC_BUILD_LICENSE_PUBLIC_KEY = $LicensePublicKey
$env:DMC_BUILD_CONTRACT_VERSION = $ContractVersion
try {
    Invoke-Checked $BashExe @("apps/dmc-server/packaging/linux/build-deb.sh", $Version, "amd64")
    Invoke-Checked $BashExe @("apps/dmc-server/packaging/linux/build-deb.sh", $Version, "arm64")
}
finally {
    if ($hadLinuxBuildUpdateKey) {
        $env:DMC_UPDATE_PUBLIC_KEY = $previousLinuxBuildUpdateKey
    }
    else {
        Remove-Item Env:DMC_UPDATE_PUBLIC_KEY -ErrorAction SilentlyContinue
    }
    if ($hadLinuxBuildLicenseKey) {
        $env:DMC_BUILD_LICENSE_PUBLIC_KEY = $previousLinuxBuildLicenseKey
    }
    else {
        Remove-Item Env:DMC_BUILD_LICENSE_PUBLIC_KEY -ErrorAction SilentlyContinue
    }
    if ($hadLinuxBuildContractVersion) {
        $env:DMC_BUILD_CONTRACT_VERSION = $previousLinuxBuildContractVersion
    }
    else {
        Remove-Item Env:DMC_BUILD_CONTRACT_VERSION -ErrorAction SilentlyContinue
    }
}

Write-Host "Assinando pacotes de atualização do servidor Linux..."
foreach ($linuxArch in @("amd64", "arm64")) {
    $serverDeb = Join-Path $RepoRoot "dist\linux\$Version\dmc-server_$($Version)_$linuxArch.deb"
    if (-not (Test-Path $serverDeb)) {
        throw "Pacote DEB do servidor Linux não encontrado: $serverDeb"
    }
    Invoke-Checked $GoExe @(
        "run", ".\tools\signing\cmd\dmc-update-sign",
        "-key", $SigningKeyPath,
        "-package", $serverDeb,
        "-version", $Version,
        "-os", "linux",
        "-arch", $linuxArch,
        "-schema", "dmc.server.update/v1",
        "-out", "$serverDeb.update.json"
    )
}

Write-Host "Gerando MSI do servidor com WiX..."
Invoke-Checked $DotNetExe @(
    $WixDll, "build", "packaging\windows\server.wxs",
    "-ext", "WixToolset.UI.wixext",
    "-ext", "WixToolset.Util.wixext",
    "-culture", "pt-BR",
    "-loc", "packaging\windows\server.pt-BR.wxl",
    "-arch", "x64",
    "-d", "ProductVersion=$Version",
    "-d", "ServerPayload=$serverPayload",
    "-d", "EulaRtfPath=$EulaRtfPath",
    "-out", $serverMsi
)

Write-Host "Assinando pacote de atualização do servidor..."
$serverUpdateManifestPath = "$serverMsi.update.json"
Invoke-Checked $GoExe @(
    "run", ".\tools\signing\cmd\dmc-update-sign",
    "-key", $SigningKeyPath,
    "-package", $serverMsi,
    "-version", $Version,
    "-os", "windows",
    "-arch", "x64",
    "-schema", "dmc.server.update/v1",
    "-out", $serverUpdateManifestPath
)

foreach ($msi in @($serverMsi, $agentMsi)) {
    $hash = (Get-FileHash $msi -Algorithm SHA256).Hash.ToLowerInvariant()
    [System.IO.File]::WriteAllText("$msi.sha256", "$hash  $(Split-Path $msi -Leaf)`n", [System.Text.UTF8Encoding]::new($false))
}
$agentHelperScript = Get-Content "tools\instalar-agente-lab.cmd" -Raw
$agentHelperScript = $agentHelperScript -replace 'set "AGENT_VERSION=[^"]+"', ('set "AGENT_VERSION=' + $Version + '"')
[System.IO.File]::WriteAllText((Join-Path $RepoRoot "dist\instalar-agente-lab.cmd"), $agentHelperScript, [System.Text.UTF8Encoding]::new($false))

Write-Host ""
Write-Host "Instaladores gerados:"
Write-Host "  $serverMsi"
Write-Host "  $agentMsi"
if ($legacyBuilt) {
    Write-Host "  $agentLegacyMsi"
}
foreach ($linuxArch in @("amd64", "arm64")) {
    Write-Host "  $(Join-Path $RepoRoot "dist\linux\$Version\dmc-server_$($Version)_$linuxArch.deb")"
    Write-Host "  $(Join-Path $RepoRoot "dist\linux\$Version\dmc-agent_$($Version)_$linuxArch.deb")"
}
