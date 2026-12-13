package deploy

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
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

// uploadFile copia um arquivo local para o destino transmitindo bytes pelo
// stdin de um processo PowerShell, sem depender de compartilhamentos SMB.
func (w *winrmSession) uploadFile(ctx context.Context, localPath, remotePath string) error {
	source, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("abrir pacote local: %w", err)
	}
	defer source.Close()

	script := fmt.Sprintf(`$out = [System.IO.File]::Create(%s)
try {
  $stdin = [System.Console]::OpenStandardInput()
  $buffer = New-Object byte[] 1048576
  while (($read = $stdin.Read($buffer, 0, $buffer.Length)) -gt 0) {
    $out.Write($buffer, 0, $read)
  }
} finally {
  $out.Close()
}`, psSingleQuoted(remotePath))

	command, err := w.shell.ExecuteWithContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", psEncodedCommand(script))
	if err != nil {
		return fmt.Errorf("iniciar cópia remota: %w", err)
	}
	// Os pipes do WinRM não têm buffer: stdout/stderr precisam ser drenados
	// continuamente ou o comando remoto nunca sinaliza término.
	var stdout, stderr bytes.Buffer
	drainDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(&stdout, command.Stdout)
		_, _ = io.Copy(&stderr, command.Stderr)
		close(drainDone)
	}()
	copyErr := make(chan error, 1)
	go func() {
		_, err := io.Copy(command.Stdin, source)
		if err == nil {
			err = command.Stdin.Close()
		}
		copyErr <- err
	}()
	command.Wait()
	<-drainDone
	if err := <-copyErr; err != nil {
		return fmt.Errorf("transmitir pacote: %w", err)
	}
	if err := command.Error(); err != nil {
		return fmt.Errorf("gravação remota do pacote: %w", err)
	}
	if command.ExitCode() != 0 {
		return fmt.Errorf("gravação remota do pacote falhou com código %d: %s", command.ExitCode(), strings.TrimSpace(stderr.String()))
	}
	return nil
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

	stage(progress, "copying")
	if err := session.uploadFile(ctx, opts.Artifacts.WindowsMSIPath, remoteMSI); err != nil {
		return err
	}

	stage(progress, "installing")
	allowInsecure := "0"
	if opts.AllowInsecureHTTP {
		allowInsecure = "1"
	}
	arguments := strings.Join([]string{
		"/i", psSingleQuoted(remoteMSI),
		"/qn", "/norestart",
		"SERVERURL=" + psSingleQuoted(opts.ServerURL),
		"ENROLLMENTCODE=" + psSingleQuoted(opts.EnrollmentCode),
		"ALLOWINSECUREHTTP=" + allowInsecure,
		"/l*v", psSingleQuoted(remoteLog),
	}, ", ")
	installScript := fmt.Sprintf(`$arguments = @(%s)
$process = Start-Process -FilePath msiexec.exe -ArgumentList $arguments -Wait -PassThru
exit $process.ExitCode`, arguments)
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
