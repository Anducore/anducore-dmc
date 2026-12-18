package deploy

import (
	"errors"
	"fmt"
	"strings"
)

// friendlyConnectError traduz falhas de conexão WinRM/SSH em mensagens que
// indicam a causa provável e a ação corretiva. Nunca inclui credenciais.
func friendlyConnectError(err error, target Target, port int) error {
	message := strings.ToLower(err.Error())

	switch {
	case strings.Contains(message, "no such host") || strings.Contains(message, "cannot find") || strings.Contains(message, "não é conhecido") || strings.Contains(message, "nodename nor servname"):
		return fmt.Errorf("o nome ou endereço %q não pôde ser resolvido na rede; confira se o nome está correto ou use o endereço IP do dispositivo", target.Host)

	case strings.Contains(message, "http error 401") || strings.Contains(message, "401 unauthorized"):
		return fmt.Errorf("acesso negado no dispositivo (HTTP 401): o usuário ou a senha estão incorretos, ou a conta não tem permissão administrativa remota; em redes workgroup, contas locais diferentes de Administrator podem ser bloqueadas pela política LocalAccountTokenFilterPolicy")

	case strings.Contains(message, "http error 403") || strings.Contains(message, "403 forbidden"):
		return fmt.Errorf("acesso proibido no dispositivo (HTTP 403): a conta autenticou, mas não tem privilégio suficiente para administrar o destino")

	case strings.Contains(message, "refused"):
		if target.OSType == "windows" {
			return fmt.Errorf("a porta %d recusou a conexão: o WinRM provavelmente não está habilitado no destino; execute \"Enable-PSRemoting -Force\" em um PowerShell elevado no dispositivo e confira se o firewall libera a porta %d", port, port)
		}
		return fmt.Errorf("a porta %d recusou a conexão: o serviço SSH provavelmente não está ativo no destino; verifique \"systemctl status ssh\" no dispositivo e se o firewall libera a porta %d", port, port)

	case strings.Contains(message, "timeout") || strings.Contains(message, "did not properly respond") || strings.Contains(message, "tempo") || strings.Contains(message, "deadline exceeded") || strings.Contains(message, "unreachable") || strings.Contains(message, "no route"):
		if target.UseTLS && target.OSType == "windows" && port == 5986 {
			return fmt.Errorf("o dispositivo não respondeu na porta %d: o listener HTTPS do WinRM não existe por padrão no Windows; desmarque HTTPS e use a porta 5985 com NTLM, ou configure o listener HTTPS no destino", port)
		}
		if target.OSType == "windows" {
			return fmt.Errorf("o dispositivo não respondeu na porta %d: o WinRM não está habilitado ou o firewall está bloqueando; no destino, execute \"Enable-PSRemoting -Force\" em um PowerShell elevado (com -SkipNetworkProfileCheck se a rede for pública) e confira a liberação da porta %d no firewall", port, port)
		}
		return fmt.Errorf("o dispositivo não respondeu na porta %d: o SSH pode estar desabilitado ou o firewall/rede está bloqueando; verifique se o host está ligado, se \"ssh\" está ativo no destino e se a porta %d está liberada", port, port)

	case strings.Contains(message, "certificate") || strings.Contains(message, "tls") || strings.Contains(message, "x509"):
		return fmt.Errorf("falha na validação do certificado HTTPS do destino: se o certificado for autoassinado, marque a opção de não validar o certificado, ou configure um certificado confiável no listener WinRM do dispositivo")
	}

	return fmt.Errorf("não foi possível conectar: %s", sanitizeRemoteError(err))
}

// friendlyAuthError traduz falhas de autenticação SSH.
func friendlyAuthError(err error, target Target) error {
	var hostKeyError *HostKeyVerificationError
	if errors.As(err, &hostKeyError) {
		return hostKeyError
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "host key ssh divergente") {
		return err
	}
	switch {
	case strings.Contains(message, "unable to authenticate") || strings.Contains(message, "permission denied") || strings.Contains(message, "authentication failed"):
		if target.AuthMethod == "key" {
			return fmt.Errorf("autenticação SSH recusada: a chave privada não foi aceita pelo destino; confira se a chave pública correspondente está autorizada para o usuário %q e se a senha da chave está correta", target.Username)
		}
		return fmt.Errorf("autenticação SSH recusada: usuário ou senha incorretos para %q, ou o servidor SSH não permite autenticação por senha; confira PasswordAuthentication no sshd do destino ou use autenticação por chave", target.Username)
	case strings.Contains(message, "handshake") || strings.Contains(message, "ssh:"):
		return fmt.Errorf("a porta respondeu, mas não como um servidor SSH válido; confira se a porta informada é realmente do SSH (padrão 22)")
	}
	return fmt.Errorf("autenticação SSH falhou: %s", sanitizeRemoteError(err))
}
