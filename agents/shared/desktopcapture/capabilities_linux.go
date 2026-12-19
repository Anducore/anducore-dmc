//go:build linux

package desktopcapture

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var captureToolInstallMutex sync.Mutex

// probePlatformCapabilities inventaria os mecanismos de captura realmente
// utilizáveis na sessão gráfica ativa sem executar nenhuma captura.
func probePlatformCapabilities(ctx context.Context) (platformCapabilities, error) {
	capabilities := platformCapabilities{}
	capabilities.DistroID = detectLinuxDistroID()
	if _, err := lookCapturePath("apt-get"); err == nil {
		capabilities.AptAvailable = true
	}
	if _, err := lookCapturePath("gnome-screenshot"); err == nil {
		capabilities.GnomeScreenshotInstalled = true
	}
	session, err := findLinuxGraphicalSession(ctx)
	if err == nil {
		capabilities.SessionType = session.Type
		capabilities.SessionUsername = session.Username
		capabilities.DesktopEnvironment = detectLinuxDesktopEnvironment(session)
		capabilities.AvailableMethods = probeLinuxAvailableMethods(ctx, session)
	} else {
		capabilities.SessionType = "none"
		capabilities.AvailableMethods = []string{}
	}
	capabilities.CanInstallGnomeScreenshot = capabilities.AptAvailable && !capabilities.GnomeScreenshotInstalled
	return capabilities, nil
}

func probeLinuxAvailableMethods(ctx context.Context, session linuxGraphicalSession) []string {
	methods := make([]string, 0, 4)
	if session.Type == "x11" {
		methods = append(methods, "native-x11")
		if _, err := lookCapturePath("import"); err == nil {
			methods = append(methods, "imagemagick")
		} else if _, err := lookCapturePath("magick"); err == nil {
			methods = append(methods, "imagemagick")
		}
	}
	if session.Type == "wayland" {
		// A presença do portal é verificada de fato dentro da sessão do usuário:
		// ele é o mecanismo de captura primário em Wayland, mas depende do
		// serviço xdg-desktop-portal existir no ambiente de desktop.
		if probePortalPresenceInSession(ctx, session) {
			methods = append(methods, "portal-xdg")
		}
		if _, err := lookCapturePath("grim"); err == nil {
			methods = append(methods, "grim")
		}
	}
	if _, err := lookCapturePath("gnome-screenshot"); err == nil {
		methods = append(methods, "gnome-screenshot")
	}
	if _, err := lookCapturePath("spectacle"); err == nil {
		methods = append(methods, "spectacle")
	}
	return methods
}

// probePortalPresenceInSession executa o subcomando portal-probe do próprio
// binário dentro da sessão gráfica, verificando se xdg-desktop-portal está
// presente no barramento da sessão sem realizar nenhuma captura.
func probePortalPresenceInSession(ctx context.Context, session linuxGraphicalSession) bool {
	executable, err := os.Executable()
	if err != nil {
		return false
	}
	output := runCaptureUserBinary(ctx, session, executable, "desktop-capture-helper", "portal-probe")
	return output.err == nil
}

// detectLinuxDesktopEnvironment identifica o ambiente de desktop por processos
// conhecidos pertencentes ao usuário da sessão, em melhor esforço. A ausência
// de identificação nunca é tratada como erro.
func detectLinuxDesktopEnvironment(session linuxGraphicalSession) string {
	account, err := user.Lookup(session.Username)
	if err != nil {
		return ""
	}
	uid, _, err := linuxCaptureUserIDs(account)
	if err != nil {
		return ""
	}
	markers := []struct {
		process     string
		environment string
	}{
		{"gnome-shell", "gnome"},
		{"plasmashell", "kde"},
		{"xfce4-session", "xfce"},
		{"cinnamon-session", "cinnamon"},
		{"mate-session", "mate"},
		{"lxqt-session", "lxqt"},
		{"sway", "sway"},
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return ""
	}
	found := ""
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if err != nil || len(cmdline) == 0 {
			continue
		}
		matched := ""
		for _, marker := range markers {
			if strings.Contains(string(cmdline), marker.process) {
				matched = marker.environment
				break
			}
		}
		if matched == "" {
			continue
		}
		status, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "status"))
		if err != nil {
			continue
		}
		if procFileOwnedByUID(string(status), uid) {
			found = matched
			break
		}
	}
	return found
}

func procFileOwnedByUID(status string, uid uint32) bool {
	needle := strconv.FormatUint(uint64(uid), 10)
	for _, line := range strings.Split(status, "\n") {
		if strings.HasPrefix(line, "Uid:") {
			fields := strings.Fields(line)
			return len(fields) >= 2 && fields[1] == needle
		}
	}
	return false
}

func detectLinuxDistroID() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "ID=") {
			return strings.ToLower(strings.Trim(strings.TrimPrefix(line, "ID="), "\"'"))
		}
	}
	return ""
}

// installPlatformCaptureTool instala somente gnome-screenshot por apt, com
// whitelist rígida, frontend não interativo e verificação final da presença
// executável. Qualquer outro pacote é recusado antes de tocar no sistema.
func installPlatformCaptureTool(ctx context.Context, tool string) (bool, string, error) {
	if tool != "gnome-screenshot" {
		return false, "", fmt.Errorf("%w: ferramenta %s fora da whitelist", errPlatformUnsupported, tool)
	}
	captureToolInstallMutex.Lock()
	defer captureToolInstallMutex.Unlock()
	if _, err := lookCapturePath("gnome-screenshot"); err == nil {
		return true, "gnome-screenshot já está instalado", nil
	}
	aptPath, err := lookCapturePath("apt-get")
	if err != nil {
		return false, "", fmt.Errorf("%w: este sistema não usa empacotamento apt", errPlatformUnsupported)
	}
	combined := strings.Builder{}
	runStep := func(args ...string) error {
		stepCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		defer cancel()
		output, runErr := runLinuxInstallCommand(stepCtx, aptPath, args...)
		combined.WriteString(output)
		if combined.Len() > 8192 {
			trimmed := combined.String()
			combined.Reset()
			combined.WriteString(trimmed[len(trimmed)-8192:])
		}
		return runErr
	}
	installErr := runStep("install", "-y", "--no-install-recommends", "gnome-screenshot")
	if installErr != nil {
		if updateErr := runStep("update"); updateErr == nil {
			installErr = runStep("install", "-y", "--no-install-recommends", "gnome-screenshot")
		}
	}
	tail := tailLines(combined.String(), 24)
	if installErr != nil {
		return false, tail, fmt.Errorf("instalar gnome-screenshot pelo apt: %s", compactCaptureError(installErr, 160))
	}
	if _, err := lookCapturePath("gnome-screenshot"); err != nil {
		return false, tail, fmt.Errorf("gnome-screenshot não ficou disponível no PATH após a instalação")
	}
	return true, tail, nil
}

func runLinuxInstallCommand(ctx context.Context, name string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, name, args...)
	output := newLimitedCaptureBuffer(16384)
	command.Stdout = output
	command.Stderr = output
	command.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"DEBIAN_FRONTEND=noninteractive",
		"LC_ALL=C",
	}
	err := command.Run()
	return string(output.Bytes()), err
}

func tailLines(text string, count int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	joined := strings.Join(lines, "\n")
	if len(joined) > 3072 {
		joined = joined[len(joined)-3072:]
	}
	return strings.TrimSpace(joined)
}
