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
	if opts.Artifacts.WindowsMSIPath == "" && opts.Artifacts.WindowsLegacyMSIPath == "" {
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
	if out, err := runCommand(ctx, "cmd.exe", "/c", "mkdir", remoteDir); err != nil && !strings.Contains(out, "already exists") {
		return fmt.Errorf("criar diretório temporário no destino falhou: %s", smbOutput(err, out))
	}

	serviceName := "dmcdeploy"
	scm, err := openSCMClient(ctx, target.Host, target.Username, target.Password)
	if err != nil {
		return err
	}
	defer scm.close(ctx)

	// Detecção de SO do alvo pelo mesmo serviço remoto usado na instalação:
	// `ver` grava a versão de NT em arquivo lido via C$. Alvos NT < 10.0
	// rejeitam o binário moderno com erro 193/1603 — a seleção do sabor do
	// pacote acontece antes de copiar qualquer MSI (ver ADR 0007).
	scm.deleteService(ctx, serviceName)
	osMajor := 0
	if err := scm.runServiceCommand(ctx, serviceName, `cmd.exe /c ver > C:\Windows\Temp\dmc-deploy\osver.txt`); err == nil {
		if verText, err := session.pollRemoteFile(ctx, remoteDir+`\osver.txt`, 90*time.Second); err == nil {
			osMajor = parseVerOutput(verText)
		}
	}
	scm.deleteService(ctx, serviceName)
	pkg, err := selectWindowsPackage(opts.Artifacts, osMajor, "")
	if err != nil {
		return err
	}
	msiName := filepath.Base(pkg.Path)

	stage(progress, "copying")
	remoteMSI := remoteDir + `\` + msiName
	if out, err := runCommand(ctx, "cmd.exe", "/c", "copy", "/y", pkg.Path, remoteMSI); err != nil {
		return fmt.Errorf("copiar o pacote para o destino falhou: %s", smbOutput(err, out))
	}

	allowInsecure := "0"
	if opts.AllowInsecureHTTP {
		allowInsecure = "1"
	}
	installScript := "@echo off\r\n" +
		`set "DMC_SRV_URL=` + opts.ServerURL + `"` + "\r\n" +
		`powershell -NoProfile -ExecutionPolicy Bypass -Command "& { $serverUrl = $env:DMC_SRV_URL; ` + WindowsAgentCleanupLine() + ` }"` + "\r\n" +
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
	// O executável do serviço é cmd.exe, que não responde ao Service Control
	// Manager: o erro 1053 é esperado e o processo continua executando até o
	// fim da instalação. Erros diferentes de 1053 são tratados como falha.
	scm.deleteService(ctx, serviceName)
	if err := scm.runServiceCommand(ctx, serviceName, `cmd.exe /c C:\Windows\Temp\dmc-deploy\install.cmd`); err != nil {
		return err
	}

	exitCodeText, err := session.pollExitCode(ctx, remoteDir+`\exitcode.txt`)
	if err != nil {
		return err
	}
	if exitCodeText != "0" && exitCodeText != "3010" {
		return fmt.Errorf("o instalador retornou código %s no destino; verifique se o usuário é administrador local e se há versão mais recente já instalada", exitCodeText)
	}

	stage(progress, "verifying")
	if !scm.serviceExists(ctx, "DMCAgent") {
		return errors.New("o serviço do agente não foi encontrado após a instalação; verifique manualmente no destino")
	}
	scm.deleteService(ctx, serviceName)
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
	// Dois estágios de diagnóstico: IPC$ valida as credenciais (autenticação
	// sempre permitida a contas válidas) e C$ valida o acesso administrativo.
	// Assim distinguimos senha errada de UAC remoto filtrando conta local.
	ipcCode, ipcOutput, err := tryWNetConnection(ctx, target, "IPC$")
	if err != nil {
		return nil, err
	}
	if ipcCode != 0 {
		return nil, friendlySMBAuthError(ipcCode, ipcOutput, target)
	}
	shareCode, shareOutput, err := tryWNetConnection(ctx, target, "C$")
	if err != nil {
		return nil, err
	}
	if shareCode != 0 {
		return nil, friendlySMBShareError(shareCode, shareOutput, target)
	}
	return &smbSession{target: target, host: target.Host}, nil
}

// tryWNetConnection estabelece uma conexão SMB com o compartilhamento
// indicado usando a API WNetAddConnection2 (a mesma do net use). A senha
// chega pelo stdin em JSON e é passada diretamente à API, sem aparecer em
// linha de comando. Retorna o código Win32 e a saída de diagnóstico.
func tryWNetConnection(ctx context.Context, target Target, share string) (int, string, error) {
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
  $resource.lpRemoteName = ('\\' + $data.host + '\' + $data.share)
  $code = [DmcWNet]::WNetAddConnection2([ref]$resource, $data.password, $data.username, 0)
  Write-Output ('SMB-WNET-CODE: ' + $code)
} catch {
  Write-Output ('SMB-SESSION-ERROR: ' + $_.Exception.Message)
  exit 1
}`
	payload, err := json.Marshal(map[string]string{
		"username": target.Username,
		"password": target.Password,
		"host":     target.Host,
		"share":    share,
	})
	if err != nil {
		return 0, "", errors.New("preparar autenticação SMB falhou")
	}
	out, err := runCommandStdin(ctx, payload, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	if err != nil && !strings.Contains(out, "SMB-WNET-CODE") {
		return 0, out, fmt.Errorf("não foi possível executar a autenticação SMB no servidor local: %s", smbOutput(err, out))
	}
	code := -1
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "SMB-WNET-CODE:") {
			fmt.Sscanf(line, "SMB-WNET-CODE: %d", &code)
		}
	}
	if code < 0 {
		return 0, out, fmt.Errorf("resposta inesperada da autenticação SMB: %s", smbOutput(err, out))
	}
	return code, out, nil
}

func (s *smbSession) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	remoteDir := `\\` + s.host + `\C$\Windows\Temp\dmc-deploy`
	_, _ = runCommand(ctx, "cmd.exe", "/c", "rmdir", "/s", "/q", remoteDir)
	_, _ = runCommand(ctx, "net.exe", "use", `\\`+s.host+`\C$`, "/delete", "/y")
}

// pollRemoteFile aguarda um arquivo remoto aparecer com conteúdo via C$.
func (s *smbSession) pollRemoteFile(ctx context.Context, uncPath string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for {
		if ctx.Err() != nil {
			return "", errors.New("a operação foi cancelada ou excedeu o tempo limite")
		}
		if time.Now().After(deadline) {
			return "", errors.New("o arquivo remoto não apareceu no tempo esperado")
		}
		out, err := runCommand(ctx, "cmd.exe", "/c", "type", uncPath)
		if err == nil {
			content := strings.TrimSpace(out)
			if content != "" {
				return content, nil
			}
		}
		select {
		case <-ctx.Done():
			return "", errors.New("a operação foi cancelada ou excedeu o tempo limite")
		case <-time.After(5 * time.Second):
		}
	}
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

// friendlySMBAuthError traduz falhas da etapa de autenticação (IPC$). Nessa
// etapa o destino ainda não avalia privilégio administrativo: erros indicam
// credenciais inválidas, formato de usuário incorreto ou alcançabilidade.
func friendlySMBAuthError(code int, output string, target Target) error {
	switch code {
	case 86, 1326:
		return fmt.Errorf("usuário ou senha incorretos para o destino; confira as credenciais — para conta local no próprio destino, use o formato USUÁRIO, .\\USUÁRIO ou NOMEDAMAQUINA\\USUÁRIO com uma única barra")
	case 2202:
		return fmt.Errorf("o formato do nome de usuário é inválido para autenticação de rede; use uma única barra no formato NOMEDAMAQUINA\\USUÁRIO, ou apenas USUÁRIO para contas locais")
	case 1909, 1331:
		return fmt.Errorf("a conta está bloqueada ou desabilitada no destino; verifique o status da conta no computador de destino")
	case 1219:
		return fmt.Errorf("já existe uma sessão SMB aberta para este destino com outras credenciais; aguarde alguns minutos ou encerre conexões anteriores no servidor (net use /delete)")
	case 53, 67, 1203:
		return fmt.Errorf("o destino não foi alcançado na rede SMB: verifique se o host está ligado, se a porta TCP 445 está liberada no firewall e se o compartilhamento de arquivos está ativo")
	case 5:
		return fmt.Errorf("acesso negado já na autenticação de rede; confira as credenciais e se a conta não está restrita por política do destino")
	}
	return fmt.Errorf("a autenticação SMB no destino falhou com código %d; verifique as credenciais e a alcançabilidade do host", code)
}

// friendlySMBShareError traduz falhas da etapa de acesso ao compartilhamento
// administrativo (C$), quando a autenticação já foi validada no IPC$.
func friendlySMBShareError(code int, output string, target Target) error {
	switch code {
	case 5:
		return fmt.Errorf("as credenciais são válidas, mas o acesso administrativo foi negado: a conta precisa ser administradora local e, em redes workgroup, contas locais diferentes de Administrator são filtradas pelo UAC remoto — no destino, execute em terminal elevado: reg add \"HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Policies\\System\" /v LocalAccountTokenFilterPolicy /t REG_DWORD /d 1 /f")
	case 53, 67, 1203:
		return fmt.Errorf("o compartilhamento administrativo C$ não está disponível no destino; verifique se o compartilhamento de arquivos está ativo e se compartilhamentos administrativos não foram desabilitados")
	}
	return fmt.Errorf("o acesso ao compartilhamento administrativo falhou com código %d mesmo com credenciais válidas; verifique privilégios administrativos da conta no destino", code)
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
