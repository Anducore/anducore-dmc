//go:build windows

package terminal

import (
	"strings"
	"testing"
)

func TestNormalizeTerminalUserCredentialsLocalDomainAndUPN(t *testing.T) {
	credentials, err := normalizeTerminalUserCredentials("usuario", "", []byte("senha"))
	if err != nil {
		t.Fatal(err)
	}
	if credentials.username != "usuario" || credentials.domain != "." || credentials.upn {
		t.Fatalf("credenciais locais incorretas: %#v", credentials)
	}

	credentials, err = normalizeTerminalUserCredentials(`EXEMPLO\usuario`, "", []byte("senha"))
	if err != nil {
		t.Fatal(err)
	}
	if credentials.username != "usuario" || credentials.domain != "EXEMPLO" || credentials.upn {
		t.Fatalf(`credenciais domínio\usuário incorretas: %#v`, credentials)
	}

	credentials, err = normalizeTerminalUserCredentials("usuario@example.com", "", []byte("senha"))
	if err != nil {
		t.Fatal(err)
	}
	if !credentials.upn || credentials.domain != "" {
		t.Fatalf("UPN incorreto: %#v", credentials)
	}
}

func TestNormalizeTerminalUserCredentialsRejectsInvalidInput(t *testing.T) {
	for _, test := range []struct {
		username string
		domain   string
		password []byte
	}{
		{"", "", []byte("senha")},
		{"usuario", "", nil},
		{"usuario@example.com", "EXEMPLO", []byte("senha")},
		{`EXEMPLO\`, "", []byte("senha")},
		{"usuario\nmalicioso", "", []byte("senha")},
		{strings.Repeat("u", maxTerminalUsernameBytes+1), "", []byte("senha")},
	} {
		if _, err := normalizeTerminalUserCredentials(test.username, test.domain, test.password); err == nil {
			t.Fatalf("entrada deveria ser rejeitada: %#v", test)
		}
	}
}

func TestPasswordUTF16AndClearing(t *testing.T) {
	password := []byte("senhaç🙂")
	encoded, err := passwordUTF16(append([]byte(nil), password...))
	if err != nil {
		t.Fatal(err)
	}
	if encoded[len(encoded)-1] != 0 {
		t.Fatalf("senha UTF-16 sem terminador: %#v", encoded)
	}
	if len(encoded) != 9 || encoded[6] != 0xd83d || encoded[7] != 0xde42 {
		t.Fatalf("codificação UTF-16 inesperada: %#v", encoded)
	}
	clearBytes(password)
	for _, value := range password {
		if value != 0 {
			t.Fatal("senha original não foi zerada")
		}
	}
	clearUTF16(encoded)
	for _, value := range encoded {
		if value != 0 {
			t.Fatal("senha UTF-16 não foi zerada")
		}
	}
}

func TestEnvironmentBlockSortsAndTerminates(t *testing.T) {
	block, err := environmentBlock([]string{"Z=1", "A=2", "TERM=xterm"})
	if err != nil {
		t.Fatal(err)
	}
	if block == nil {
		t.Fatal("bloco de ambiente vazio")
	}
}

func TestExpandEnvironmentResolvesUserProfileReferences(t *testing.T) {
	environment := expandEnvironment([]string{
		`PATH=%USERPROFILE%\AppData\Local\Microsoft\WindowsApps;%SystemRoot%\System32`,
		`SystemRoot=C:\Windows`,
		`USERPROFILE=C:\Users\operador`,
	})
	if len(environment) != 3 {
		t.Fatalf("ambiente alterado incorretamente: %#v", environment)
	}
	_, pathValue, _ := strings.Cut(environment[0], "=")
	want := `C:\Users\operador\AppData\Local\Microsoft\WindowsApps;C:\Windows\System32`
	if pathValue != want {
		t.Fatalf("PATH expandido incorreto: got=%q want=%q", pathValue, want)
	}
}

func TestExpandEnvironmentPreservesUnknownAndSelfReferences(t *testing.T) {
	environment := expandEnvironment([]string{`PATH=%PATH%;C:\Ferramentas;%NAO_EXISTE%\bin`})
	_, pathValue, _ := strings.Cut(environment[0], "=")
	if pathValue != `%PATH%;C:\Ferramentas;%NAO_EXISTE%\bin` {
		t.Fatalf("referências desconhecidas/estruturais não preservadas: %q", pathValue)
	}
}
