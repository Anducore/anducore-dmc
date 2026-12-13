package deploy

import (
	"errors"
	"strings"
	"testing"
)

func winTarget() Target {
	return Target{Host: "192.168.68.59", OSType: "windows", Username: "administrator"}
}

func TestFriendlyConnectErrorTimeoutWinRM(t *testing.T) {
	err := errors.New(`unknown error Post "http://192.168.68.59:5985/wsman": dial tcp 192.168.68.59:5985: connectex: A connection attempt failed because the connected party did not properly respond after a period of time`)
	friendly := friendlyConnectError(err, winTarget(), 5985)
	if !strings.Contains(friendly.Error(), "Enable-PSRemoting") {
		t.Fatalf("esperava orientação de habilitar WinRM, obteve: %s", friendly)
	}
	if strings.Contains(friendly.Error(), "connectex") {
		t.Fatalf("mensagem ainda contém erro técnico bruto: %s", friendly)
	}
}

func TestFriendlyConnectErrorTimeoutWinRMHTTPS(t *testing.T) {
	target := winTarget()
	target.UseTLS = true
	err := errors.New("dial tcp 192.168.68.59:5986: connectex: timeout")
	friendly := friendlyConnectError(err, target, 5986)
	if !strings.Contains(friendly.Error(), "não existe por padrão") {
		t.Fatalf("esperava orientação sobre listener HTTPS, obteve: %s", friendly)
	}
}

func TestFriendlyConnectErrorRefusedSSH(t *testing.T) {
	target := Target{Host: "10.0.0.5", OSType: "linux", Username: "root"}
	err := errors.New("dial tcp 10.0.0.5:22: connectex: No connection could be made because the target machine actively refused it")
	friendly := friendlyConnectError(err, target, 22)
	if !strings.Contains(friendly.Error(), "SSH") || !strings.Contains(friendly.Error(), "recusou") {
		t.Fatalf("esperava orientação sobre SSH inativo, obteve: %s", friendly)
	}
}

func TestFriendlyConnectErrorDNS(t *testing.T) {
	err := errors.New(`dial tcp: lookup maquina-inexistente: no such host`)
	friendly := friendlyConnectError(err, winTarget(), 5985)
	if !strings.Contains(friendly.Error(), "não pôde ser resolvido") {
		t.Fatalf("esperava orientação de DNS, obteve: %s", friendly)
	}
}

func TestFriendlyConnectErrorUnauthorized(t *testing.T) {
	err := errors.New("http error 401: unauthorized")
	friendly := friendlyConnectError(err, winTarget(), 5985)
	if !strings.Contains(friendly.Error(), "acesso negado") {
		t.Fatalf("esperava orientação de credenciais, obteve: %s", friendly)
	}
}

func TestFriendlyAuthErrorSSHPassword(t *testing.T) {
	target := Target{Host: "10.0.0.5", OSType: "linux", Username: "root", AuthMethod: "password"}
	err := errors.New("ssh: handshake failed: ssh: unable to authenticate, attempted methods [none password]")
	friendly := friendlyAuthError(err, target)
	if !strings.Contains(friendly.Error(), "usuário ou senha incorretos") {
		t.Fatalf("esperava orientação de credencial SSH, obteve: %s", friendly)
	}
}

func TestFriendlyAuthErrorSSHKey(t *testing.T) {
	target := Target{Host: "10.0.0.5", OSType: "linux", Username: "ubuntu", AuthMethod: "key"}
	err := errors.New("ssh: handshake failed: ssh: unable to authenticate")
	friendly := friendlyAuthError(err, target)
	if !strings.Contains(friendly.Error(), "chave privada") {
		t.Fatalf("esperava orientação sobre chave, obteve: %s", friendly)
	}
}
