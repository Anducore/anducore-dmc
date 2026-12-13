package update

import "strings"

func NormalizeArch(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "amd64", "x86_64", "x64":
		return "amd64"
	case "arm64", "aarch64":
		return "arm64"
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

func SupportedArch(value string) bool {
	switch NormalizeArch(value) {
	case "amd64", "arm64":
		return true
	default:
		return false
	}
}

func shellSingleQuoted(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func ApplyScript(packagePath, logPath string) string {
	quotedPackage := shellSingleQuoted(packagePath)
	quotedLog := shellSingleQuoted(logPath)
	return "#!/bin/sh\n" +
		"set -u\n" +
		"exec >>" + quotedLog + " 2>&1\n" +
		"echo 'dmc-agent-update-start'\n" +
		"dpkg -i " + quotedPackage + "\n" +
		"rc=$?\n" +
		"echo \"dpkg_exit_code=$rc\"\n" +
		"if [ \"$rc\" -ne 0 ]; then\n" +
		"  systemctl start dmc-agent.service || true\n" +
		"fi\n" +
		"exit \"$rc\"\n"
}
