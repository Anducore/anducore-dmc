package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// installWindowsSMB instala o agente no estilo PsExec: copia o MSI pelo
// compartilhamento administrativo C$ (porta 445) e executa a instalação por
// um serviço remoto criado via RPC do Service Control Manager sobre o pipe
// SMB svcctl. Não depende de WinRM nem de WMI/DCOM (portas dinâmicas).
// Disponível apenas quando o próprio servidor DMC executa em Windows, pois
// usa os clientes nativos SMB/RPC do sistema operacional.
func installWindowsSMB(ctx context.Context, target Target, opts Options, progress ProgressFunc) error {
	if runtime.GOOS != "windows" {
		return errors.New("a instalação via SMB/RPC está disponível apenas quando o servidor DMC executa em Windows")
	}
	if opts.Artifacts.WindowsMSIPath == "" {
		return errors.New("pacote MSI do agente não está disponível no servidor")
	}
	if target.Password == "" {
		return errors.New("o método SMB/RPC exige autenticação por senha")
	}

	stage(progress, "connecting")
	session, err := openSMBSession(ctx, target)
	if err != nil {
		return err
	}
	defer session.close()

	uncRoot := `\\` + target.Host + `\C$`
	remoteDir := uncRoot + `\Windows\Temp\dmc-deploy`
	msiName := filepath.Base(opts.Artifacts.WindowsMSIPath)

	stage(progress, "copying")
	if out, err := runCommand(ctx, "cmd.exe", "/c", "mkdir", remoteDir); err != nil && !strings.Contains(out, "already exists") {
		return fmt.Errorf("criar diretório temporário no destino falhou: %s", smbOutput(err, out))
	}
	remoteMSI := remoteDir + `\` + msiName
	if out, err := runCommand(ctx, "cmd.exe", "/c", "copy", "/y", opts.Artifacts.WindowsMSIPath, remoteMSI); err != nil {
		return fmt.Errorf("copiar o pacote para o destino falhou: %s", smbOutput(err, out))
	}

	allowInsecure := "0"
	if opts.AllowInsecureHTTP {
		allowInsecure = "1"
	}
	installScript := "@echo off\r\n" +
		`msiexec /i "C:\Windows\Temp\dmc-deploy\` + msiName + `" /qn /norestart` +
		` SERVERURL="` + opts.ServerURL + `"` +
		` ENROLLMENTCODE="` + opts.EnrollmentCode + `"` +
		` ALLOWINSECUREHTTP=` + allowInsecure +
		` /l*v "C:\Windows\Temp\dmc-deploy\msiexec.log"` + "\r\n" +
		"echo %errorlevel% > \"C:\\Windows\\Temp\\dmc-deploy\\exitcode.txt\"\r\n"
	scriptPath, err := writeLocalTempFile("dmc-install-*.cmd", installScript)
	if err != nil {
		return errors.New("preparar script de instalação falhou")
	}
	defer os.Remove(scriptPath)
	if out, err := runCommand(ctx, "cmd.exe", "/c", "copy", "/y", scriptPath, remoteDir+`\install.cmd`); err != nil {
		return fmt.Errorf("copiar o script de instalação falhou: %s", smbOutput(err, out))
	}

	stage(progress, "installing")
	serviceName := "dmcdeploy"
	// O executável do serviço é cmd.exe, que não responde ao Service Control
	// Manager: o erro 1053 é esperado e o processo continua executando até o
	// fim da instalação. Erros diferentes de 1053 são tratados como falha.
	_, _ = runCommand(ctx, "sc.exe", `\\`+target.Host, "delete", serviceName)
	if out, err := runCommand(ctx, "sc.exe", `\\`+target.Host, "create", serviceName, "binPath=", `cmd.exe /c C:\Windows\Temp\dmc-deploy\install.cmd`, "start=", "demand"); err != nil {
		return fmt.Errorf("criar o serviço remoto de instalação falhou: %s", smbServiceError(out))
	}
	if out, err := runCommand(ctx, "sc.exe", `\\`+target.Host, "start", serviceName); err != nil && !strings.Contains(out, "1053") {
		return fmt.Errorf("iniciar a instalação remota falhou: %s", smbServiceError(out))
	}

	exitCodeText, err := session.pollExitCode(ctx, remoteDir+`\exitcode.txt`)
	if err != nil {
		return err
	}
	if exitCodeText != "0" && exitCodeText != "3010" {
		return fmt.Errorf("o instalador retornou código %s no destino; verifique se o usuário é administrador local e se há versão mais recente já instalada", exitCodeText)
	}

	stage(progress, "verifying")
	out, err := runCommand(ctx, "sc.exe", `\\`+target.Host, "query", "DMCAgent")
	if err != nil || !strings.Contains(out, "DMCAgent") {
		return errors.New("o serviço do agente não foi encontrado após a instalação; verifique manualmente no destino")
	}
	return nil
}

type smbSession struct {
	target Target
	host   string
}

// openSMBSession estabelece uma sessão SMB autenticada no compartilhamento
// administrativo do destino usando as credenciais em memória. A senha chega
// ao PowerShell pelo stdin, nunca pela linha de comando.
func openSMBSession(ctx context.Context, target Target) (*smbSession, error) {
	// A sessão SMB é estabelecida pela API WNetAddConnection2 (a mesma usada
	// pelo net use), porque New-PSDrive -Persist exige letra de unidade e não
	// aceita nome arbitrário. A senha chega pelo stdin em JSON e é passada
	// diretamente à API, sem aparecer em linha de comando.
	script := `$ErrorActionPreference = 'Stop'
try {
  $data = [Console]::In.ReadToEnd() | ConvertFrom-Json
  $source = @'
using System;
using System.Runtime.InteropServices;
public static class DmcWNet {
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
  public struct NETRESOURCE {
    public int dwScope;
    public int dwType;
    public int dwDisplayType;
    public int dwUsage;
    public string lpLocalName;
    public string lpRemoteName;
    public string lpComment;
    public string lpProvider;
  }
  [DllImport("mpr.dll", CharSet = CharSet.Unicode)]
  public static extern int WNetAddConnection2(ref NETRESOURCE netResource, string password, string username, int flags);
}
'@
  Add-Type -TypeDefinition $source
  $resource = New-Object DmcWNet+NETRESOURCE
  $resource.dwType = 1
  $resource.lpRemoteName = ('\\' + $data.host + '\C$')
  $code = [DmcWNet]::WNetAddConnection2([ref]$resource, $data.password, $data.username, 0)
  if ($code -ne 0) {
    Write-Output ('SMB-SESSION-ERROR: WNetAddConnection2 erro ' + $code)
    exit 1
  }
  Write-Output 'SMB-SESSION-OK'
} catch {
  Write-Output ('SMB-SESSION-ERROR: ' + $_.Exception.Message)
  exit 1
}`
	payload, err := json.Marshal(map[string]string{
		"username": target.Username,
		"password": target.Password,
		"host":     target.Host,
	})
	if err != nil {
		return nil, errors.New("preparar autenticação SMB falhou")
	}
	out, err := runCommandStdin(ctx, payload, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	if err != nil || !strings.Contains(out, "SMB-SESSION-OK") {
		return nil, friendlySMBError(out, target)
	}
	return &smbSession{target: target, host: target.Host}, nil
}

func (s *smbSession) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	remoteDir := `\\` + s.host + `\C$\Windows\Temp\dmc-deploy`
	_, _ = runCommand(ctx, "sc.exe", `\\`+s.host, "delete", "dmcdeploy")
	_, _ = runCommand(ctx, "cmd.exe", "/c", "rmdir", "/s", "/q", remoteDir)
	_, _ = runCommand(ctx, "net.exe", "use", `\\`+s.host+`\C$`, "/delete", "/y")
}

// pollExitCode aguarda o arquivo de código de saída da instalação remota.
func (s *smbSession) pollExitCode(ctx context.Context, uncPath string) (string, error) {
	deadline := time.Now().Add(10 * time.Minute)
	for {
		if ctx.Err() != nil {
			return "", errors.New("a instalação foi cancelada ou excedeu o tempo limite")
		}
		if time.Now().After(deadline) {
			return "", errors.New("a instalação não concluiu em 10 minutos; verifique o destino manualmente — o MSI pode estar aguardando alguma condição ou o serviço não iniciou")
		}
		out, err := runCommand(ctx, "cmd.exe", "/c", "type", uncPath)
		if err == nil {
			code := strings.TrimSpace(out)
			if code != "" {
				return code, nil
			}
		}
		select {
		case <-ctx.Done():
			return "", errors.New("a instalação foi cancelada ou excedeu o tempo limite")
		case <-time.After(5 * time.Second):
		}
	}
}

func writeLocalTempFile(pattern, content string) (string, error) {
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if _, err := file.WriteString(content); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, name, args...)
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	err := command.Run()
	return output.String(), err
}

func runCommandStdin(ctx context.Context, stdin []byte, name string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, name, args...)
	command.Stdin = bytes.NewReader(stdin)
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	err := command.Run()
	return output.String(), err
}

func smbOutput(err error, out string) string {
	trimmed := strings.TrimSpace(out)
	if trimmed != "" {
		if len(trimmed) > 200 {
			trimmed = trimmed[:200]
		}
		return trimmed
	}
	return sanitizeRemoteError(err)
}

// friendlySMBError traduz falhas da sessão SMB em orientação acionável.
func friendlySMBError(output string, target Target) error {
	message := strings.ToLower(output)
	switch {
	case strings.Contains(message, "erro 1326") || strings.Contains(message, "error 1326") || strings.Contains(message, "erro 86") || strings.Contains(message, "error 86") || strings.Contains(message, "erro 5") || strings.Contains(message, "access is denied") || strings.Contains(message, "acesso negado") || strings.Contains(message, "logon failure") || strings.Contains(message, "user name or password") || strings.Contains(message, "username or password"):
		return fmt.Errorf("acesso negado no compartilhamento administrativo: usuário ou senha incorretos, ou a conta não é administradora local do destino; em redes workgroup, contas locais diferentes de Administrator são bloqueadas remotamente pela política LocalAccountTokenFilterPolicy")
	case strings.Contains(message, "erro 1219") || strings.Contains(message, "error 1219"):
		return fmt.Errorf("já existe uma sessão SMB aberta para este destino com credenciais diferentes; aguarde alguns minutos ou encerre conexões anteriores no servidor (net use /delete)")
	case strings.Contains(message, "erro 1203") || strings.Contains(message, "erro 53") || strings.Contains(message, "erro 67") || strings.Contains(message, "error 1203") || strings.Contains(message, "error 53") || strings.Contains(message, "error 67") || strings.Contains(message, "network path was not found") || strings.Contains(message, "network name cannot be found") || strings.Contains(message, "caminho"):
		return fmt.Errorf("o compartilhamento administrativo não foi alcançado: verifique se o destino está ligado, se a porta TCP 445 está liberada no firewall e se o compartilhamento de arquivos está ativo")
	case strings.Contains(message, "timeout") || strings.Contains(message, "did not properly respond") || strings.Contains(message, "unreachable"):
		return fmt.Errorf("o dispositivo não respondeu na porta 445: verifique se o host está ligado, se o compartilhamento de arquivos/impressoras está habilitado e se o firewall libera SMB")
	case strings.Contains(message, "no such host") || strings.Contains(message, "cannot find"):
		return fmt.Errorf("o nome ou endereço %q não pôde ser resolvido na rede; confira o nome ou use o endereço IP", target.Host)
	}
	trimmed := strings.TrimSpace(output)
	if len(trimmed) > 200 {
		trimmed = trimmed[:200]
	}
	if trimmed == "" {
		trimmed = "falha desconhecida ao autenticar no compartilhamento"
	}
	return fmt.Errorf("não foi possível abrir a sessão SMB no destino: %s", trimmed)
}

// smbServiceError traduz erros do sc.exe remoto.
func smbServiceError(output string) string {
	message := strings.ToLower(output)
	switch {
	case strings.Contains(message, "access is denied") || strings.Contains(message, "acesso negado") || strings.Contains(message, "openprocess") || strings.Contains(message, "failed 5"):
		return "acesso negado ao gerenciador de serviços do destino; a conta precisa ser administradora local e o UAC remoto pode estar bloqueando contas locais (LocalAccountTokenFilterPolicy)"
	case strings.Contains(message, "1073") || strings.Contains(message, "exists"):
		return "já existe um serviço de instalação conflitante no destino; tente novamente"
	}
	trimmed := strings.TrimSpace(output)
	if len(trimmed) > 200 {
		trimmed = trimmed[:200]
	}
	return trimmed
}
