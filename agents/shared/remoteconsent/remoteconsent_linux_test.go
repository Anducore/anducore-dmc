//go:build linux

package remoteconsent

import "testing"

func TestChooseLinuxGraphicalSessionPrefersActiveGraphicalUserSession(t *testing.T) {
	sessions := []linuxConsentSession{
		{ID: "1", Username: "root", State: "active", Type: "tty", Class: "user"},
		{ID: "2", Username: "maria", State: "closing", Type: "wayland", Class: "user"},
		{ID: "3", Username: "joao", State: "active", Type: "x11", Class: "user", Display: ":0"},
	}
	session, ok := chooseLinuxGraphicalSession(sessions)
	if !ok || session.ID != "3" {
		t.Fatalf("sessão escolhida incorreta: %+v ok=%v", session, ok)
	}
}

func TestParseLinuxSessionProperties(t *testing.T) {
	session := parseLinuxSessionProperties("7", "Name=maria\nState=active\nType=wayland\nClass=user\nDisplay=\n")
	if session.ID != "7" || session.Username != "maria" || session.State != "active" || session.Type != "wayland" || session.Class != "user" {
		t.Fatalf("propriedades parseadas incorretamente: %+v", session)
	}
}

func TestLatin1BytesPreservesPortugueseAccents(t *testing.T) {
	converted := latin1Bytes("Autorização necessária — usuário não respondeu")
	for _, r := range "Autorização necessária — usuário" {
		_ = r
	}
	if len([]byte(converted)) == 0 {
		t.Fatalf("conversão latin1 vazia")
	}
	// O em-dash U+2014 está fora de Latin-1 e precisa virar '?'.
	if got := latin1Bytes("—"); got != "?" {
		t.Fatalf("caractere fora de Latin-1 deveria virar '?', obtido %q", got)
	}
	// Acentos de português estão em Latin-1 e devem ser preservados em byte único.
	if got := latin1Bytes("çãé"); len([]byte(got)) != 3 {
		t.Fatalf("acentos latin1 deveriam ocupar um byte cada, obtido %q", got)
	}
}

func TestWrapDialogTextRespectsLimitAndParagraphs(t *testing.T) {
	lines := wrapDialogText("palavra " + string(make([]byte, 0)) + "repetida repetida repetida repetida repetida repetida repetida repetida repetida repetida repetida\n\nnovo parágrafo", 40)
	for _, line := range lines {
		if len([]rune(line)) > 40 {
			t.Fatalf("linha excede o limite de quebra: %q", line)
		}
	}
	if len(lines) < 4 {
		t.Fatalf("quebra deveria produzir várias linhas com parágrafo vazio, obtido %v", lines)
	}
	if lines[len(lines)-1] != "novo parágrafo" {
		t.Fatalf("última linha deveria ser o novo parágrafo, obtido %q", lines[len(lines)-1])
	}
}
