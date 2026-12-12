//go:build linux

package main

import "testing"

func TestParseOSRelease(t *testing.T) {
	value := parseOSRelease("NAME=\"Ubuntu\"\nVERSION_ID=\"24.04\"\nPRETTY_NAME=\"Ubuntu 24.04 LTS\"\n")
	if value != "Ubuntu 24.04 LTS" {
		t.Fatalf("PRETTY_NAME incorreto: %q", value)
	}
	value = parseOSRelease("NAME=Debian\nVERSION=\"12 (bookworm)\"\n")
	if value != "Debian 12 (bookworm)" {
		t.Fatalf("fallback de versão incorreto: %q", value)
	}
}
