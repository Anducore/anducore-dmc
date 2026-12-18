package deploy

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// HostKeyVerificationError indica que a host key apresentada pelo destino não
// corresponde ao fingerprint previamente aprovado/persistido para o alvo.
type HostKeyVerificationError struct {
	Expected string
	Actual   string
}

func (err *HostKeyVerificationError) Error() string {
	return fmt.Sprintf("host key SSH divergente: esperado %s, recebido %s; a conexão foi recusada para evitar interceptação ou troca do dispositivo", err.Expected, err.Actual)
}

// NormalizeHostKeyFingerprint aceita fingerprint no formato OpenSSH
// SHA256:<base64>, com ou sem o prefixo/padding, e devolve a forma canônica.
func NormalizeHostKeyFingerprint(value string) (string, error) {
	normalized := strings.TrimSpace(value)
	normalized = strings.TrimPrefix(normalized, "SHA256:")
	normalized = strings.TrimRight(normalized, "=")
	if len(normalized) != 43 {
		return "", errors.New("fingerprint de host key SSH inválido; use o formato SHA256:<base64>")
	}
	decoded, err := base64.RawStdEncoding.DecodeString(normalized)
	if err != nil || len(decoded) != 32 {
		return "", errors.New("fingerprint de host key SSH inválido; use o formato SHA256:<base64>")
	}
	return "SHA256:" + normalized, nil
}

func hostKeyFingerprintMatches(expected, actual string) bool {
	normalizedExpected, err := NormalizeHostKeyFingerprint(expected)
	if err != nil {
		return false
	}
	expectedBytes, expectedErr := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(normalizedExpected, "SHA256:"))
	actualBytes, actualErr := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(actual, "SHA256:"))
	return expectedErr == nil && actualErr == nil && subtle.ConstantTimeCompare(expectedBytes, actualBytes) == 1
}

func sshHostKeyCallback(expectedFingerprint string) ssh.HostKeyCallback {
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		actual := ssh.FingerprintSHA256(key)
		if !hostKeyFingerprintMatches(expectedFingerprint, actual) {
			return &HostKeyVerificationError{Expected: expectedFingerprint, Actual: actual}
		}
		return nil
	}
}

// sshConfig monta autenticação e verificação estrita de host key por pinning.
// O fingerprint precisa ser descoberto/aprovado previamente pelo administrador;
// nunca aceitamos uma chave desconhecida implicitamente.
func sshConfig(target Target) (*ssh.ClientConfig, error) {
	fingerprint, err := NormalizeHostKeyFingerprint(target.HostKeySHA256)
	if err != nil {
		return nil, errors.New("fingerprint da host key SSH não informado para este alvo; use a descoberta de host key antes de implantar")
	}
	config := &ssh.ClientConfig{
		User:            target.Username,
		HostKeyCallback: sshHostKeyCallback(fingerprint),
		Timeout:         15 * time.Second,
	}
	switch target.AuthMethod {
	case "", "password":
		if target.Password == "" {
			return nil, errors.New("credencial de destino sem senha")
		}
		config.Auth = append(config.Auth, ssh.Password(target.Password), ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for index := range questions {
				answers[index] = target.Password
			}
			return answers, nil
		}))
	case "key":
		if target.PrivateKey == "" {
			return nil, errors.New("chave privada SSH não informada")
		}
		var signer ssh.Signer
		var err error
		if target.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(target.PrivateKey), []byte(target.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(target.PrivateKey))
		}
		if err != nil {
			return nil, fmt.Errorf("chave privada SSH inválida: %w", err)
		}
		config.Auth = append(config.Auth, ssh.PublicKeys(signer))
		if target.Password != "" {
			config.Auth = append(config.Auth, ssh.Password(target.Password))
		}
	default:
		return nil, fmt.Errorf("método de autenticação SSH não suportado: %s", target.AuthMethod)
	}
	return config, nil
}

func sshDial(ctx context.Context, target Target) (*ssh.Client, error) {
	config, err := sshConfig(target)
	if err != nil {
		return nil, err
	}
	port := target.Port
	if port == 0 {
		port = 22
	}
	address := net.JoinHostPort(target.Host, fmt.Sprintf("%d", port))
	dialer := net.Dialer{Timeout: 15 * time.Second}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		port := target.Port
		if port == 0 {
			port = 22
		}
		return nil, friendlyConnectError(err, target, port)
	}
	type dialResult struct {
		client *ssh.Client
		err    error
	}
	resultChannel := make(chan dialResult, 1)
	go func() {
		sshConnection, channels, requests, err := ssh.NewClientConn(connection, address, config)
		if err != nil {
			resultChannel <- dialResult{err: err}
			return
		}
		resultChannel <- dialResult{client: ssh.NewClient(sshConnection, channels, requests)}
	}()
	select {
	case <-ctx.Done():
		_ = connection.Close()
		return nil, ctx.Err()
	case result := <-resultChannel:
		if result.err != nil {
			_ = connection.Close()
			return nil, friendlyAuthError(result.err, target)
		}
		return result.client, nil
	}
}

// sshRun executa um comando shell no destino e retorna stdout, stderr e código de saída.
func sshRun(client *ssh.Client, command string, stdin []byte) (string, string, int, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", "", -1, fmt.Errorf("abrir sessão SSH: %w", err)
	}
	defer session.Close()
	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr
	if stdin != nil {
		session.Stdin = bytes.NewReader(stdin)
	}
	err = session.Run(command)
	exitCode := 0
	if err != nil {
		var exitError *ssh.ExitError
		if errors.As(err, &exitError) {
			exitCode = exitError.ExitStatus()
		} else {
			return stdout.String(), stderr.String(), -1, err
		}
	}
	return stdout.String(), stderr.String(), exitCode, nil
}

// shSingleQuoted escapa um valor para uso em string shell de aspas simples.
func shSingleQuoted(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// runElevated executa um script como root no destino. Quando o usuário não é
// root, usa sudo sem senha quando disponível ou sudo -S recebendo a senha pelo
// stdin, nunca pela linha de comando.
func runElevated(client *ssh.Client, target Target, script string) (string, string, int, error) {
	if target.Username == "root" {
		return sshRun(client, "sh -c "+shSingleQuoted(script), nil)
	}
	_, _, code, err := sshRun(client, "sudo -n true", nil)
	if err == nil && code == 0 {
		return sshRun(client, "sudo -n -- sh -c "+shSingleQuoted(script), nil)
	}
	if target.Password == "" {
		return "", "", -1, errors.New("o usuário SSH não é root e não possui sudo sem senha; use root, configure sudo sem senha ou use autenticação por senha")
	}
	return sshRun(client, "sudo -S -p '' -- sh -c "+shSingleQuoted(script), []byte(target.Password+"\n"))
}

func linuxInstallScript(remoteDEB, remoteConfig string) string {
	quotedDEB := shSingleQuoted(remoteDEB)
	quotedConfig := shSingleQuoted(remoteConfig)
	return strings.Join([]string{
		"set -e",
		"install -d -m 700 /etc/dmc",
		"if [ ! -f /etc/dmc/dmc-agent.json ]; then install -m 600 " + quotedConfig + " /etc/dmc/dmc-agent.json; fi",
		"rm -f " + quotedConfig,
		"dpkg -i " + quotedDEB,
		"rm -f " + quotedDEB,
	}, " && ")
}

func installLinux(ctx context.Context, target Target, opts Options, progress ProgressFunc) error {
	if len(opts.Artifacts.LinuxDEBPaths) == 0 {
		return errors.New("nenhum pacote DEB do agente está disponível no servidor; copie os artefatos oficiais para o diretório de atualizações")
	}

	stage(progress, "connecting")
	client, err := sshDial(ctx, target)
	if err != nil {
		return err
	}
	defer client.Close()

	stdout, _, code, err := sshRun(client, "uname -m", nil)
	if err != nil || code != 0 {
		return fmt.Errorf("detectar arquitetura do destino falhou: %s", firstDetail(err, stdout, code))
	}
	var arch string
	switch strings.TrimSpace(stdout) {
	case "x86_64":
		arch = "amd64"
	case "aarch64", "arm64":
		arch = "arm64"
	default:
		return fmt.Errorf("arquitetura de destino não suportada: %s", strings.TrimSpace(stdout))
	}
	debPath, ok := opts.Artifacts.LinuxDEBPaths[arch]
	if !ok || debPath == "" {
		return fmt.Errorf("pacote DEB %s não está disponível no servidor; copie o artefato oficial para o diretório de atualizações", arch)
	}

	stage(progress, "copying")
	remoteDEB := "/tmp/dmc-agent-deploy.deb"
	remoteConfig := "/tmp/dmc-agent-deploy.json"
	debData, err := os.ReadFile(debPath)
	if err != nil {
		return fmt.Errorf("ler pacote DEB local: %w", err)
	}
	if err := sshUploadBytes(client, debData, remoteDEB); err != nil {
		return fmt.Errorf("copiar pacote DEB: %w", err)
	}
	defer func() {
		_, _, _, _ = sshRun(client, "rm -f "+shSingleQuoted(remoteDEB)+" "+shSingleQuoted(remoteConfig), nil)
	}()

	configJSON, err := json.Marshal(map[string]any{
		"server_url":          opts.ServerURL,
		"enrollment_code":     opts.EnrollmentCode,
		"allow_insecure_http": opts.AllowInsecureHTTP,
	})
	if err != nil {
		return errors.New("montar configuração de autorregistro")
	}
	if err := sshUploadBytes(client, configJSON, remoteConfig); err != nil {
		return fmt.Errorf("copiar configuração de autorregistro: %w", err)
	}

	stage(progress, "installing")
	installScript := linuxInstallScript(remoteDEB, remoteConfig)
	stdout, stderr, code, err := runElevated(client, target, installScript)
	if err != nil {
		return fmt.Errorf("instalação remota falhou: %s", sanitizeRemoteError(err))
	}
	if code != 0 {
		return fmt.Errorf("instalação remota retornou código %d%s", code, tailOfOutput(stderr, stdout))
	}

	stage(progress, "verifying")
	stdout, _, code, err = sshRun(client, "systemctl is-active dmc-agent.service 2>/dev/null; systemctl is-enabled dmc-agent.service 2>/dev/null", nil)
	if err != nil || code != 0 {
		return fmt.Errorf("verificar o serviço do agente falhou: %s", firstDetail(err, stdout, code))
	}
	lines := strings.Fields(stdout)
	if len(lines) == 0 || (lines[0] != "active" && lines[0] != "activating") {
		return fmt.Errorf("o serviço do agente não está ativo após a instalação (estado: %s)", strings.TrimSpace(stdout))
	}
	return nil
}

// ScanSSHHostKey consulta somente a host key pública do serviço SSH de um
// destino. A sonda encerra o handshake logo após capturar a chave, antes de
// tentar autenticação; portanto não requer nem recebe credenciais.
func ScanSSHHostKey(ctx context.Context, host string, port int) (fingerprint, keyType string, err error) {
	if port == 0 {
		port = 22
	}
	address := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return "", "", friendlyConnectError(err, Target{Host: host, OSType: "linux"}, port)
	}
	defer connection.Close()

	var capturedKey ssh.PublicKey
	probeFinished := errors.New("sonda de host key concluída")
	config := &ssh.ClientConfig{
		User:    "dmc-hostkey-probe",
		Timeout: 10 * time.Second,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			capturedKey = key
			return probeFinished
		},
	}
	type scanResult struct {
		err error
	}
	resultChannel := make(chan scanResult, 1)
	go func() {
		sshConnection, _, _, connErr := ssh.NewClientConn(connection, address, config)
		if sshConnection != nil {
			_ = sshConnection.Close()
		}
		resultChannel <- scanResult{err: connErr}
	}()
	select {
	case <-ctx.Done():
		_ = connection.Close()
		return "", "", ctx.Err()
	case result := <-resultChannel:
		if capturedKey != nil {
			return ssh.FingerprintSHA256(capturedKey), capturedKey.Type(), nil
		}
		if result.err != nil {
			return "", "", friendlyConnectError(result.err, Target{Host: host, OSType: "linux"}, port)
		}
		return "", "", errors.New("o serviço SSH não apresentou uma host key")
	}
}

func sshUploadBytes(client *ssh.Client, data []byte, remotePath string) error {
	inner := "cat > " + shSingleQuoted(remotePath)
	_, stderr, code, err := sshRun(client, "sh -c "+shSingleQuoted(inner), data)
	if err != nil {
		return fmt.Errorf("transmissão SSH: %w", err)
	}
	if code != 0 {
		return fmt.Errorf("gravação remota falhou com código %d: %s", code, strings.TrimSpace(stderr))
	}
	return nil
}
