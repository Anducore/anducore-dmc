//go:build windows

package main

import "testing"

func TestWindowsOSVersionUsesCorrectedProductName(t *testing.T) {
	got := windowsOSVersion("Windows 10 Pro", "23H2", "22631")
	want := "Windows 11 Pro 23H2 (build 22631)"
	if got != want {
		t.Fatalf("versão=%q, esperado %q", got, want)
	}
}

func TestNormalizeWindowsProductNameDetectsWindows11ByBuild(t *testing.T) {
	tests := []struct {
		name    string
		product string
		build   string
		want    string
	}{
		{name: "windows 11 pro reported as windows 10", product: "Windows 10 Pro", build: "22631", want: "Windows 11 Pro"},
		{name: "windows 11 enterprise reported as windows 10", product: "Windows 10 Enterprise", build: "22000", want: "Windows 11 Enterprise"},
		{name: "already windows 11", product: "Windows 11 Pro", build: "22631", want: "Windows 11 Pro"},
		{name: "windows 10 remains before threshold", product: "Windows 10 Pro", build: "19045", want: "Windows 10 Pro"},
		{name: "server is not rewritten", product: "Windows Server 2025 Standard", build: "26100", want: "Windows Server 2025 Standard"},
		{name: "invalid build keeps product", product: "Windows 10 Pro", build: "invalid", want: "Windows 10 Pro"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizeWindowsProductName(test.product, test.build); got != test.want {
				t.Fatalf("produto=%q, esperado %q", got, test.want)
			}
		})
	}
}
