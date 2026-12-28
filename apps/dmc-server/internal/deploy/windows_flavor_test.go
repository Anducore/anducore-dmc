package deploy

import (
	"strings"
	"testing"
)

func TestParseWindowsOSVersion(t *testing.T) {
	cases := []struct {
		name        string
		output      string
		wantMajor   int
		wantCaption string
		wantOK      bool
	}{
		{"server 2012 r2", "6.3|Microsoft Windows Server 2012 R2 Standard\r\n", 6, "Microsoft Windows Server 2012 R2 Standard", true},
		{"windows 11", "10.0|Microsoft Windows 11 Pro\n", 10, "Microsoft Windows 11 Pro", true},
		{"saída com linhas extras", "aviso qualquer\n10.0|Windows 11\n", 10, "Windows 11", true},
		{"sem caption", "6.3\n", 6, "", true},
		{"lixo", "não é versão", 0, "", false},
		{"vazio", "", 0, "", false},
		{"só ponto", ".\n", 0, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			major, caption, ok := parseWindowsOSVersion(tc.output)
			if major != tc.wantMajor || caption != tc.wantCaption || ok != tc.wantOK {
				t.Fatalf("parseWindowsOSVersion(%q) = (%d, %q, %v)", tc.output, major, caption, ok)
			}
		})
	}
}

func TestParseVerOutput(t *testing.T) {
	cases := []struct {
		text string
		want int
	}{
		{"Microsoft Windows [versão 6.3.9600]", 6},
		{"Microsoft Windows [Version 10.0.20348.1547]", 10},
		{"\r\nMicrosoft Windows [versão 6.1.7601]\r\n", 6},
		{"sem versão", 0},
		{"", 0},
	}
	for _, tc := range cases {
		if got := parseVerOutput(tc.text); got != tc.want {
			t.Fatalf("parseVerOutput(%q) = %d, esperado %d", tc.text, got, tc.want)
		}
	}
}

func TestSelectWindowsPackage(t *testing.T) {
	artifacts := Artifacts{
		WindowsMSIPath:            `C:\updates\windows\x64\agent.msi`,
		WindowsMSISHA256:          "aa",
		WindowsMSISizeBytes:       100,
		WindowsLegacyMSIPath:      `C:\updates\windows\x64-legacy\agent-legacy.msi`,
		WindowsLegacyMSISHA256:    "bb",
		WindowsLegacyMSISizeBytes: 90,
	}

	pkg, err := selectWindowsPackage(artifacts, 10, "Windows 11")
	if err != nil || pkg.Arch != "x64" || pkg.Path != artifacts.WindowsMSIPath {
		t.Fatalf("NT 10 deveria selecionar pacote moderno: %+v, %v", pkg, err)
	}

	pkg, err = selectWindowsPackage(artifacts, 6, "Windows Server 2012 R2")
	if err != nil || pkg.Arch != "x64-legacy" || pkg.Path != artifacts.WindowsLegacyMSIPath || pkg.SHA256 != "bb" {
		t.Fatalf("NT 6.x deveria selecionar pacote legado: %+v, %v", pkg, err)
	}

	// Detecção indisponível (major 0) mantém o comportamento anterior: pacote padrão.
	pkg, err = selectWindowsPackage(artifacts, 0, "")
	if err != nil || pkg.Arch != "x64" {
		t.Fatalf("detecção indisponível deveria usar pacote padrão: %+v, %v", pkg, err)
	}

	// Alvo legado sem pacote legado publicado: falha explicando o motivo.
	_, err = selectWindowsPackage(Artifacts{WindowsMSIPath: `C:\agent.msi`}, 6, "Microsoft Windows Server 2012 R2")
	if err == nil || !strings.Contains(err.Error(), "agente legado") || !strings.Contains(err.Error(), "Server 2012 R2") {
		t.Fatalf("erro deveria citar pacote legado e o SO detectado: %v", err)
	}

	// Sem nenhum pacote disponível, NT 10 ainda exige o MSI moderno.
	_, err = selectWindowsPackage(Artifacts{}, 10, "")
	if err == nil || !strings.Contains(err.Error(), "não está disponível") {
		t.Fatalf("erro deveria indicar pacote ausente: %v", err)
	}
}

func TestWindowsPackageDownloadURLByArch(t *testing.T) {
	if got := windowsPackageDownloadURL("x64"); got != "/api/v1/agent-updates/windows/x64/download" {
		t.Fatalf("URL moderna incorreta: %s", got)
	}
	if got := windowsPackageDownloadURL("x64-legacy"); got != "/api/v1/agent-updates/windows/x64-legacy/download" {
		t.Fatalf("URL legada incorreta: %s", got)
	}
}
