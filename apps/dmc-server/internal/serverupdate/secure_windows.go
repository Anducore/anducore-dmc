//go:build windows

package serverupdate

import (
	"fmt"
	"os/exec"

	"golang.org/x/sys/windows"
)

func currentUserSID() string {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		return ""
	}
	defer token.Close()
	tokenUser, err := token.GetTokenUser()
	if err != nil {
		return ""
	}
	return tokenUser.User.Sid.String()
}

// SecurePrivateDirectory restringe a área local de atualização à identidade do
// serviço, SYSTEM e administradores, evitando herança ampla padrão de ProgramData no Windows.
func SecurePrivateDirectory(path string) error {
	grants := []string{"*S-1-5-18:(OI)(CI)F", "*S-1-5-32-544:(OI)(CI)F"}
	if sid := currentUserSID(); sid != "" && sid != "S-1-5-18" {
		grants = append(grants, "*"+sid+":(OI)(CI)F")
	}
	args := append([]string{path, "/inheritance:r", "/grant:r"}, grants...)
	command := exec.Command("icacls", args...)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("restringir permissões da área de atualização: %w: %s", err, string(output))
	}
	return nil
}
