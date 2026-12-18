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
// MSI do agente. O destino baixa o pacote diretamente do servidor (pull), em
// vez de receber os bytes pelo stdin do WinRM: o transporte NTLM do WinRM
// limita a sessão a uma única conexão TCP e o polling de saída da biblioteca
// bloqueia essa conexão enquanto aguarda produção do comando, o que afogava
// a transmissão por stdin a ponto de inviabilizar a cópia.
const windowsPackageDownloadURL = "/api/v1/agent-updates/windows/x64/download"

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
	return fmt.Sprintf(`$arguments = @(%s)
$process = Start-Process -FilePath msiexec.exe -ArgumentList $arguments -Wait -PassThru
exit $process.ExitCode`, arguments)
}

func installWindows(ctx context.Context, target Target, opts Options, progress ProgressFunc) error {
	if opts.Artifacts.WindowsMSIPath == "" {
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
	msiName := filepath.Base(opts.Artifacts.WindowsMSIPath)
	remoteMSI := remoteDir + `\` + msiName
	remoteLog := remoteDir + `\dmc-agent-install.log`
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_, _, _, _ = session.runPS(cleanupCtx, fmt.Sprintf(`Remove-Item -Recurse -Force -ErrorAction SilentlyContinue %s`, psSingleQuoted(remoteDir)))
	}()

	if opts.Artifacts.WindowsMSISHA256 == "" || opts.Artifacts.WindowsMSISizeBytes == 0 {
		return errors.New("integridade do pacote MSI indisponível no manifesto do servidor; reinstale o pacote de atualização de agentes")
	}

	stage(progress, "copying")
	downloadURL := strings.TrimRight(opts.ServerURL, "/") + windowsPackageDownloadURL
	copyScript := downloadPackageScript(downloadURL, remoteMSI, opts.Artifacts.WindowsMSISHA256, opts.Artifacts.WindowsMSISizeBytes)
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
