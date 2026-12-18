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
