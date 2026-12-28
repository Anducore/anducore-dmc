// Package deploy executa a instalação remota assistida de agentes DMC em
// dispositivos Windows (WinRM) e Linux (SSH). As credenciais de destino são
// efêmeras: trafegam apenas em memória durante a tarefa e nunca são
// persistidas, registradas em log ou incluídas em mensagens de erro.
package deploy

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Target descreve um dispositivo de destino de uma instalação remota.
type Target struct {
	Host               string
	OSType             string // "windows" ou "linux"
	Port               int
	Username           string
	AuthMethod         string // windows: "ntlm"|"basic"; linux: "password"|"key"
	Password           string // efêmera, nunca persistida
	PrivateKey         string // efêmera, nunca persistida (PEM OpenSSH)
	Passphrase         string // efêmera, senha da chave privada quando houver
	UseTLS             bool   // WinRM HTTPS (5986) quando verdadeiro
	InsecureSkipVerify bool   // não validar certificado TLS do WinRM
	Protocol           string // windows: "winrm" (padrão) ou "smb_rpc"
	HostKeySHA256      string // fingerprint SHA256 da host key SSH exigida em alvos Linux
}

// Artifacts aponta para os pacotes de instalação disponíveis no servidor.
type Artifacts struct {
	WindowsMSIPath            string
	WindowsMSISHA256          string // hash do manifesto assinado; verificado no destino após o download
	WindowsMSISizeBytes       uint64 // tamanho esperado do MSI conforme o manifesto assinado
	WindowsLegacyMSIPath      string // MSI do sabor legado (alvos NT < 10.0), quando publicado — ver ADR 0007
	WindowsLegacyMSISHA256    string
	WindowsLegacyMSISizeBytes uint64
	LinuxDEBPaths             map[string]string // "amd64"/"arm64" -> caminho do .deb
}

// Options reúne os parâmetros comuns de um lote de implantação.
type Options struct {
	ServerURL         string
	AllowInsecureHTTP bool
	EnrollmentCode    string
	Artifacts         Artifacts
}

// ProgressFunc recebe transições de etapa ("connecting", "copying",
// "installing", "verifying", "cleanup"). Detalhes de falha são retornados
// pelo erro final de InstallTarget.
type ProgressFunc func(stage string)

// TargetTimeout limita a duração total da instalação em um único alvo.
const TargetTimeout = 15 * time.Minute

// InstallTarget executa o fluxo completo de instalação remota em um alvo.
// O erro retornado nunca contém senhas, chaves ou segredos da operação.
func InstallTarget(ctx context.Context, target Target, opts Options, progress ProgressFunc) error {
	ctx, cancel := context.WithTimeout(ctx, TargetTimeout)
	defer cancel()
	if opts.EnrollmentCode == "" {
		return errors.New("código de ativação do lote não informado")
	}
	if opts.ServerURL == "" {
		return errors.New("endereço do servidor não informado")
	}
	switch target.OSType {
	case "windows":
		if target.Protocol == "smb_rpc" {
			return installWindowsSMB(ctx, target, opts, progress)
		}
		return installWindows(ctx, target, opts, progress)
	case "linux":
		return installLinux(ctx, target, opts, progress)
	default:
		return fmt.Errorf("sistema operacional de destino não suportado: %s", target.OSType)
	}
}

func stage(progress ProgressFunc, name string) {
	if progress != nil {
		progress(name)
	}
}
