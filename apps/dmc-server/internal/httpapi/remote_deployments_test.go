package httpapi

import (
	"strings"
	"testing"
)

func validTarget() remoteDeploymentTargetRequest {
	return remoteDeploymentTargetRequest{
		Host:       "192.168.0.10",
		OSType:     "windows",
		Username:   "administrator",
		AuthMethod: "ntlm",
		Password:   "segredo",
	}
}

func TestValidateRemoteTargetAcceptsWindowsNTLM(t *testing.T) {
	if err := validateRemoteTarget(validTarget()); err != nil {
		t.Fatalf("alvo válido rejeitado: %v", err)
	}
}

func TestValidateRemoteTargetRejectsBasicWithoutTLS(t *testing.T) {
	target := validTarget()
	target.AuthMethod = "basic"
	if err := validateRemoteTarget(target); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("esperava erro de HTTPS, obteve: %v", err)
	}
	target.UseTLS = true
	if err := validateRemoteTarget(target); err != nil {
		t.Fatalf("basic com TLS deveria ser aceito: %v", err)
	}
}

func TestValidateRemoteTargetRejectsInvalidHost(t *testing.T) {
	target := validTarget()
	target.Host = "host com espacos"
	if err := validateRemoteTarget(target); err == nil {
		t.Fatal("host inválido aceito")
	}
}

func TestValidateRemoteTargetLinuxKeyRequiresPrivateKey(t *testing.T) {
	target := validTarget()
	target.OSType = "linux"
	target.AuthMethod = "key"
	target.Password = ""
	target.SSHHostKeySHA256 = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	if err := validateRemoteTarget(target); err == nil {
		t.Fatal("chave ausente aceita")
	}
	target.PrivateKey = "-----BEGIN OPENSSH PRIVATE KEY-----"
	if err := validateRemoteTarget(target); err != nil {
		t.Fatalf("chave presente rejeitada: %v", err)
	}
}

func TestValidateRemoteTargetLinuxPasswordRequired(t *testing.T) {
	target := validTarget()
	target.OSType = "linux"
	target.AuthMethod = "password"
	target.Password = ""
	target.SSHHostKeySHA256 = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	if err := validateRemoteTarget(target); err == nil {
		t.Fatal("senha ausente aceita")
	}
}

func TestValidateRemoteTargetLinuxRequiresHostKeyFingerprint(t *testing.T) {
	target := validTarget()
	target.OSType = "linux"
	target.AuthMethod = "password"
	if err := validateRemoteTarget(target); err == nil || !strings.Contains(err.Error(), "host key") {
		t.Fatalf("esperava exigência de host key, obteve: %v", err)
	}
	target.SSHHostKeySHA256 = "invalido"
	if err := validateRemoteTarget(target); err == nil {
		t.Fatal("fingerprint inválido aceito")
	}
	target.SSHHostKeySHA256 = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	if err := validateRemoteTarget(target); err != nil {
		t.Fatalf("fingerprint válido rejeitado: %v", err)
	}
}

func TestValidateRemoteTargetRejectsUnknownOS(t *testing.T) {
	target := validTarget()
	target.OSType = "macos"
	if err := validateRemoteTarget(target); err == nil {
		t.Fatal("sistema não suportado aceito")
	}
}
