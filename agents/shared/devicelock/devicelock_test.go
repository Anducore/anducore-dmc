package devicelock

import "testing"

func TestParseLoginctlSessionIDs(t *testing.T) {
	output := "  3 1000 andre seat0 tty1\n  7 1001 maria seat0\n  3 1000 andre seat0 tty1\n2 sessions listed.\n"
	ids := parseLoginctlSessionIDs(output)
	if len(ids) != 2 || ids[0] != "3" || ids[1] != "7" {
		t.Fatalf("ids incorretos: %#v", ids)
	}
}

func TestParseLoginctlCanLock(t *testing.T) {
	if !parseLoginctlCanLock("Id=3\nName=andre\nCanLock=yes\n") {
		t.Fatal("CanLock=yes não foi reconhecido")
	}
	if parseLoginctlCanLock("Id=3\nCanLock=no\n") {
		t.Fatal("CanLock=no não deveria ser reconhecido como compatível")
	}
	if parseLoginctlCanLock("Id=3\n") {
		t.Fatal("ausência de CanLock não deveria ser tratada como compatível")
	}
}
