package deploy

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/masterzen/winrm"
)

func psEncodedCommand(script string) string {
	encoded := utf16.Encode([]rune(script))
	bytesLE := make([]byte, 0, len(encoded)*2)
	for _, value := range encoded {
		bytesLE = append(bytesLE, byte(value), byte(value>>8))
	}
	return base64.StdEncoding.EncodeToString(bytesLE)
}

// psSingleQuoted escapa um valor para uso em string PowerShell de aspas simples.
func psSingleQuoted(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func winrmPort(target Target) int {
	if target.Port != 0 {
		return target.Port
	}
	if target.UseTLS {
		return 5986
	}
	return 5985
}

func winrmClient(target Target) (*winrm.Client, error) {
	port := winrmPort(target)
	endpoint := winrm.NewEndpoint(target.Host, port, target.UseTLS, target.InsecureSkipVerify, nil, nil, nil, 60*time.Second)
	params := winrm.NewParameters("PT60S", "en-US", 512*1024)
	switch target.AuthMethod {
	case "", "ntlm":
		params.TransportDecorator = func() winrm.Transporter { return winrm.NewClientNTLMWithDial(nil) }
	case "basic":
		if !target.UseTLS {
			return nil, errors.New("autenticação Basic do WinRM só é permitida sobre HTTPS")
		}
	default:
		return nil, fmt.Errorf("método de autenticação WinRM não suportado: %s", target.AuthMethod)
	}
	return winrm.NewClientWithParameters(endpoint, target.Username, target.Password, params)
}

type winrmSession struct {
	client *winrm.Client
	shell  *winrm.Shell
}

func (w *winrmSession) close() {
	_ = w.shell.Close()
}

// runPS executa um script PowerShell e retorna stdout, stderr e código de saída.
func (w *winrmSession) runPS(ctx context.Context, script string) (string, string, int, error) {
	command, err := w.shell.ExecuteWithContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", psEncodedCommand(script))
	if err != nil {
		return "", "", -1, err
	}
	var stdout, stderr bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(&stdout, command.Stdout)
		close(done)
	}()
	var stderrDone = make(chan struct{})
	go func() {
		_, _ = io.Copy(&stderr, command.Stderr)
		close(stderrDone)
	}()
	command.Wait()
	<-done
	<-stderrDone
	return stdout.String(), stderr.String(), command.ExitCode(), command.Error()
}

// windowsPackageDownloadURL é o endpoint público do servidor DMC que serve o
// MSI do agente no domínio de atualização indicado ("x64" ou "x64-legacy").
// O destino baixa o pacote diretamente do servidor (pull), em vez de receber
// os bytes pelo stdin do WinRM: o transporte NTLM do WinRM limita a sessão a
// uma única conexão TCP e o polling de saída da biblioteca bloqueia essa
// conexão enquanto aguarda produção do comando, o que afogava a transmissão
// por stdin a ponto de inviabilizar a cópia.
func windowsPackageDownloadURL(arch string) string {
	return "/api/v1/agent-updates/windows/" + arch + "/download"
}

// downloadPackageScript gera o PowerShell que baixa o MSI do servidor DMC no
// destino, com novas tentativas e verificação de tamanho e SHA-256 contra os
// valores do manifesto assinado. A validação de certificado TLS é desligada
// porque a integridade já é garantida criptograficamente pelo hash — e o
// artefato é público, sem nada confidencial em trânsito; isso evita falhas
// com certificados autoassinados comuns em redes empresariais.
func downloadPackageScript(downloadURL, remotePath, expectedSHA256 string, expectedSize uint64) string {
	return fmt.Sprintf(`[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
[System.Net.ServicePointManager]::ServerCertificateValidationCallback = { $true }
$url = %s
$out = %s
$expectedSize = %d
$expectedHash = %s
$attempt = 0
$downloaded = $false
while (-not $downloaded) {
  $attempt++
  try {
    if (Test-Path $out) { Remove-Item $out -Force -ErrorAction SilentlyContinue }
    $client = New-Object System.Net.WebClient
    try {
      $client.DownloadFile($url, $out)
    } finally {
      $client.Dispose()
    }
    $downloaded = $true
  } catch {
    if ($attempt -ge 3) {
      [Console]::Error.WriteLine('falha ao baixar o pacote do servidor DMC após ' + $attempt + ' tentativas: ' + $_.Exception.Message)
      exit 20
    }
    Start-Sleep -Seconds 3
  }
}
$item = Get-Item $out
if ($item.Length -ne $expectedSize) {
  [Console]::Error.WriteLine('tamanho do pacote baixado diverge do manifesto: ' + $item.Length + ' bytes')
  exit 21
}
$hash = (Get-FileHash -Path $out -Algorithm SHA256).Hash
if ($hash -ne $expectedHash) {
  [Console]::Error.WriteLine('verificação de integridade SHA-256 do pacote falhou')
  exit 22
}
exit 0`, psSingleQuoted(downloadURL), psSingleQuoted(remotePath), expectedSize, psSingleQuoted(expectedSHA256))
}

// windowsInstallScript gera o PowerShell que executa o msiexec no destino.
// Todos os elementos do array precisam ser strings citadas: itens nus como
// /i ou /norestart são interpretados pelo parser do PowerShell como operador
// de divisão sem operandos e quebram o script inteiro com erro de parse
// (MissingArgument) antes de qualquer execução do msiexec.
func windowsInstallScript(remoteMSI, remoteLog string, opts Options) string {
	allowInsecure := "0"
	if opts.AllowInsecureHTTP {
		allowInsecure = "1"
	}
	arguments := strings.Join([]string{
		psSingleQuoted("/i"), psSingleQuoted(remoteMSI),
		psSingleQuoted("/qn"), psSingleQuoted("/norestart"),
		psSingleQuoted("SERVERURL=" + opts.ServerURL),
		psSingleQuoted("ENROLLMENTCODE=" + opts.EnrollmentCode),
		psSingleQuoted("ALLOWINSECUREHTTP=" + allowInsecure),
		psSingleQuoted("/l*v"), psSingleQuoted(remoteLog),
	}, ", ")
	return fmt.Sprintf(`$serverUrl = %s
%s
$arguments = @(%s)
$process = Start-Process -FilePath msiexec.exe -ArgumentList $arguments -Wait -PassThru
exit $process.ExitCode`, psSingleQuoted(opts.ServerURL), WindowsAgentCleanupScript(), arguments)
}

// windowsAgentCleanupStatements descreve a pré-limpeza de estado órfão de
// instalações anteriores do agente, executada antes do msiexec. A identidade
// só é preservada quando já existe um agente funcional apontando para ESTE
// servidor — serviço presente e dmc-agent.json íntegro com device_id e o
// mesmo server_url. Em qualquer outro caso (JSON de outro servidor ou de
// instalação já removida, arquivo corrompido, restos de desinstalação) o
// serviço e os processos remanescentes são encerrados e o estado em
// ProgramData e no registro é apagado, permitindo que o autorregistro ocorra
// do zero. O chamador precisa definir a variável $serverUrl antes do trecho.
func windowsAgentCleanupStatements() []string {
	return []string{
		`$stateDir = Join-Path $env:ProgramData 'Anducore\DMC\Agent'`,
		`$jsonPath = Join-Path $stateDir 'dmc-agent.json'`,
		`$keepIdentity = $false`,
		`if ((Test-Path -LiteralPath $jsonPath) -and (Get-Service -Name DMCAgent -ErrorAction SilentlyContinue)) { try { $previous = Get-Content -LiteralPath $jsonPath -Raw | ConvertFrom-Json; $keepIdentity = ($previous.device_id -and ([string]$previous.server_url).TrimEnd('/') -eq $serverUrl.TrimEnd('/')) } catch { $keepIdentity = $false } }`,
		`if ($keepIdentity) { Write-Output 'agente existente apontando para este servidor; identidade preservada' } else { $service = Get-Service -Name DMCAgent -ErrorAction SilentlyContinue; if ($null -ne $service -and $service.Status -ne 'Stopped') { Stop-Service -Name DMCAgent -Force -ErrorAction SilentlyContinue }; Get-Process -Name 'dmc-agent','dmc-stream-h264' -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue; if (Test-Path -LiteralPath $stateDir) { Remove-Item -Recurse -Force -LiteralPath $stateDir -ErrorAction SilentlyContinue; Write-Output 'estado de instalacao anterior removido' }; Remove-Item -Recurse -Force -LiteralPath 'HKLM:\SOFTWARE\Anducore\DMC\Agent' -ErrorAction SilentlyContinue }`,
	}
}

// WindowsAgentCleanupScript retorna a pré-limpeza em formato de script
// multilinha, para embutir em sessões PowerShell remotas.
func WindowsAgentCleanupScript() string {
	return strings.Join(windowsAgentCleanupStatements(), "\n")
}

// WindowsAgentCleanupLine retorna a mesma pré-limpeza em linha única, para
// embutir em "powershell -Command" ou arquivos .cmd.
func WindowsAgentCleanupLine() string {
	return strings.Join(windowsAgentCleanupStatements(), "; ") + ";"
}

// windowsPackage é o MSI selecionado para o alvo conforme a versão de NT
// detectada: o sabor moderno (domínio "x64") exige Windows 10/Server 2016 ou
// superior, porque o toolchain Go atual emite binários que o loader de NT 6.x
// rejeita com erro 193 antes mesmo de o processo nascer. Alvos anteriores
// exigem o pacote do sabor legado (domínio "x64-legacy"), compilado com
// toolchain compatível com NT 6.x — ver ADR 0007.
type windowsPackage struct {
	Path      string
	SHA256    string
	SizeBytes uint64
	Arch      string
}

// detectWindowsOSScript emite "major.minor|caption" do sistema operacional do
// destino. A caption do CIM deixa o diagnóstico legível ("Microsoft Windows
// Server 2012 R2"); a versão major decide o sabor do pacote.
func detectWindowsOSScript() string {
	return `$v = [Environment]::OSVersion.Version
$caption = ''
try { $caption = (Get-CimInstance Win32_OperatingSystem -ErrorAction Stop).Caption } catch { }
if ($caption -eq '') { $caption = 'Windows NT ' + $v.ToString() }
Write-Output ($v.Major.ToString() + '.' + $v.Minor.ToString() + '|' + $caption)
exit 0`
}

// parseWindowsOSVersion extrai a versão major de NT da saída de
// detectWindowsOSScript. Retorna ok=false quando o formato não é reconhecido,
// caso em que a seleção recai no pacote padrão (comportamento anterior à
// detecção).
func parseWindowsOSVersion(output string) (major int, caption string, ok bool) {
	line := strings.TrimSpace(output)
	if idx := strings.LastIndex(line, "\n"); idx >= 0 {
		line = line[idx+1:]
	}
	parts := strings.SplitN(line, "|", 2)
	versionPart := strings.TrimSpace(parts[0])
	if len(parts) == 2 {
		caption = strings.TrimSpace(parts[1])
	}
	dot := strings.Index(versionPart, ".")
	if dot <= 0 {
		return 0, caption, false
	}
	var n int
	if _, err := fmt.Sscanf(versionPart[:dot], "%d", &n); err != nil || n <= 0 {
		return 0, caption, false
	}
	return n, caption, true
}

// parseVerOutput extrai a versão major de NT da saída do comando `ver`
// ("Microsoft Windows [versão 6.3.9600]", com rótulo localizado). Retorna 0
// quando nenhuma versão é reconhecida.
func parseVerOutput(text string) int {
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			continue
		}
		end := i
		for end < len(text) && text[end] >= '0' && text[end] <= '9' {
			end++
		}
		if end < len(text) && text[end] == '.' {
			var n int
			if _, err := fmt.Sscanf(text[i:end], "%d", &n); err == nil && n > 0 {
				return n
			}
		}
		i = end
	}
	return 0
}

// selectWindowsPackage escolhe o pacote conforme a versão major do NT do alvo.
// osMajor <= 0 significa detecção indisponível e segue o pacote padrão — a
// detecção é aditiva e nunca bloqueia um fluxo que funcionaria antes dela.
func selectWindowsPackage(artifacts Artifacts, osMajor int, osCaption string) (windowsPackage, error) {
	if osMajor <= 0 || osMajor >= 10 {
		if artifacts.WindowsMSIPath == "" {
			return windowsPackage{}, errors.New("pacote MSI do agente não está disponível no servidor")
		}
		return windowsPackage{Path: artifacts.WindowsMSIPath, SHA256: artifacts.WindowsMSISHA256, SizeBytes: artifacts.WindowsMSISizeBytes, Arch: "x64"}, nil
	}
	if artifacts.WindowsLegacyMSIPath != "" {
		return windowsPackage{Path: artifacts.WindowsLegacyMSIPath, SHA256: artifacts.WindowsLegacyMSISHA256, SizeBytes: artifacts.WindowsLegacyMSISizeBytes, Arch: "x64-legacy"}, nil
	}
	caption := strings.TrimSpace(osCaption)
	if caption == "" {
		caption = fmt.Sprintf("Windows NT %d.x", osMajor)
	}
	return windowsPackage{}, fmt.Errorf("o destino executa %s, anterior ao mínimo do pacote padrão (Windows 10/Server 2016) — este alvo requer o pacote de agente legado, que não está publicado neste servidor", caption)
}

func installWindows(ctx context.Context, target Target, opts Options, progress ProgressFunc) error {
	if opts.Artifacts.WindowsMSIPath == "" && opts.Artifacts.WindowsLegacyMSIPath == "" {
		return errors.New("pacote MSI do agente não está disponível no servidor")
	}
	if target.Password == "" {
		return errors.New("credencial de destino sem senha; WinRM exige autenticação por senha nesta etapa")
	}

	stage(progress, "connecting")
	client, err := winrmClient(target)
	if err != nil {
		return err
	}
	shell, err := client.CreateShell()
	if err != nil {
		return friendlyConnectError(err, target, winrmPort(target))
	}
	session := &winrmSession{client: client, shell: shell}
	defer session.close()

	remoteDir := `C:\Windows\Temp\dmc-deploy`
	if _, stderr, code, err := session.runPS(ctx, fmt.Sprintf(`New-Item -ItemType Directory -Force -Path %s | Out-Null; exit 0`, psSingleQuoted(remoteDir))); err != nil || code != 0 {
		return fmt.Errorf("preparar diretório temporário remoto falhou: %s", firstDetail(err, stderr, code))
	}

	// Detecção de SO do alvo: seleciona o sabor do pacote antes de qualquer
	// download. Alvos NT < 10.0 (2012 R2 e anteriores) recusam o binário
	// moderno com erro 193/1603 no msiexec — a seleção evita instalar o
	// pacote errado ou falhar sem explicação.
	osOutput, _, osCode, osErr := session.runPS(ctx, detectWindowsOSScript())
	osMajor, osCaption := 0, ""
	if osErr == nil && osCode == 0 {
		osMajor, osCaption, _ = parseWindowsOSVersion(osOutput)
	}
	pkg, err := selectWindowsPackage(opts.Artifacts, osMajor, osCaption)
	if err != nil {
		return err
	}

	msiName := filepath.Base(pkg.Path)
	remoteMSI := remoteDir + `\` + msiName
	remoteLog := remoteDir + `\dmc-agent-install.log`
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_, _, _, _ = session.runPS(cleanupCtx, fmt.Sprintf(`Remove-Item -Recurse -Force -ErrorAction SilentlyContinue %s`, psSingleQuoted(remoteDir)))
	}()

	if pkg.SHA256 == "" || pkg.SizeBytes == 0 {
		return errors.New("integridade do pacote MSI indisponível no manifesto do servidor; reinstale o pacote de atualização de agentes")
	}

	stage(progress, "copying")
	downloadURL := strings.TrimRight(opts.ServerURL, "/") + windowsPackageDownloadURL(pkg.Arch)
	copyScript := downloadPackageScript(downloadURL, remoteMSI, pkg.SHA256, pkg.SizeBytes)
	_, copyStderr, copyCode, copyErr := session.runPS(ctx, copyScript)
	if copyErr != nil {
		return fmt.Errorf("download do pacote no destino falhou: %s", sanitizeRemoteError(copyErr))
	}
	if copyCode != 0 {
		return fmt.Errorf("download ou verificação do pacote falhou no destino%s — confirme se o dispositivo alcança o endereço do servidor %s", tailOfOutput(copyStderr, ""), opts.ServerURL)
	}

	stage(progress, "installing")
	installScript := windowsInstallScript(remoteMSI, remoteLog, opts)
	stdout, stderr, code, err := session.runPS(ctx, installScript)
	if err != nil {
		return fmt.Errorf("execução do instalador remoto falhou: %s", sanitizeRemoteError(err))
	}
	if code != 0 && code != 3010 {
		return fmt.Errorf("o instalador retornou código %d%s", code, tailOfOutput(stderr, stdout))
	}

	stage(progress, "verifying")
	verifyScript := `$service = Get-Service -Name DMCAgent -ErrorAction SilentlyContinue
if ($null -eq $service) { exit 1 }
exit 0`
	if _, verifyErr, verifyCode, err := session.runPS(ctx, verifyScript); err != nil || verifyCode != 0 {
		return fmt.Errorf("o serviço do agente não foi encontrado após a instalação%s", firstDetail(err, verifyErr, verifyCode))
	}
	return nil
}

func sanitizeRemoteError(err error) string {
	message := err.Error()
	// Erros de transporte WinRM/SSH não devem vazar credenciais; trunca respostas longas.
	if len(message) > 300 {
		message = message[:300]
	}
	return message
}

func tailOfOutput(stderr, stdout string) string {
	combined := strings.TrimSpace(stderr + " " + stdout)
	if combined == "" {
		return ""
	}
	if len(combined) > 200 {
		combined = combined[len(combined)-200:]
	}
	return ": " + combined
}

func firstDetail(err error, stderr string, code int) string {
	if err != nil {
		return sanitizeRemoteError(err)
	}
	if trimmed := strings.TrimSpace(stderr); trimmed != "" {
		if len(trimmed) > 200 {
			trimmed = trimmed[:200]
		}
		return trimmed
	}
	return fmt.Sprintf("código de saída %d", code)
}
