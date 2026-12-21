//go:build linux

package uninstallprot

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

const maxUninstallPromptAttempts = 5

// promptUninstallPassword lê a senha interativamente no terminal de controle
// sem eco. A instalação/remoção de pacotes frequentemente executa sem
// terminal interativo (atualizações automáticas, ferramentas de deploy);
// nesse caso o fluxo legítimo é fornecer a senha pela variável de ambiente
// DMC_UNINSTALL_PASSWORD.
func promptUninstallPassword(state State) (bool, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false, errors.New("proteção de desinstalação ativa e não há terminal interativo para pedir a senha; use a variável de ambiente DMC_UNINSTALL_PASSWORD com a senha definida no servidor DMC")
	}
	defer tty.Close()

	fd := int(tty.Fd())
	original, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return false, fmt.Errorf("ler atributos do terminal: %w", err)
	}
	noEcho := *original
	noEcho.Lflag &^= unix.ECHO
	noEcho.Lflag |= unix.ICANON | syscall.ISIG
	reader := bufio.NewReader(tty)

	for attempt := 1; attempt <= maxUninstallPromptAttempts; attempt++ {
		fmt.Fprintf(tty, "O agente Anducore DMC é protegido contra desinstalação.\nInforme a senha de desinstalação definida no servidor DMC (tentativa %d de %d): ", attempt, maxUninstallPromptAttempts)
		if err := unix.IoctlSetTermios(fd, unix.TCSETS, &noEcho); err != nil {
			return false, fmt.Errorf("desativar eco do terminal: %w", err)
		}
		line, readErr := reader.ReadString('\n')
		_ = unix.IoctlSetTermios(fd, unix.TCSETS, original)
		fmt.Fprintln(tty)
		if readErr != nil && len(line) == 0 {
			return false, fmt.Errorf("ler senha do terminal: %w", readErr)
		}
		password := trimLineEnding(line)
		if VerifyPassword(state, password) {
			zeroBytes([]byte(password))
			return true, nil
		}
		if attempt < maxUninstallPromptAttempts {
			fmt.Fprintln(tty, "Senha incorreta.")
		}
	}
	return false, errors.New("número máximo de tentativas de senha excedido")
}

func trimLineEnding(value string) string {
	for len(value) > 0 && (value[len(value)-1] == '\n' || value[len(value)-1] == '\r') {
		value = value[:len(value)-1]
	}
	return value
}

func zeroBytes(data []byte) {
	for index := range data {
		data[index] = 0
	}
}
