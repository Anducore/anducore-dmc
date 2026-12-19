//go:build linux

package desktopcapture

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const maxCapturePNGBytes = 32 * 1024 * 1024

type linuxGraphicalSession struct {
	ID         string
	Username   string
	State      string
	Type       string
	Class      string
	Display    string
	LockedHint bool
}

type linuxCapturedImage struct {
	data      []byte
	mechanism string
	warnings  []string
}

type captureCommandOutput struct {
	stdout []byte
	stderr string
	err    error
}

var (
	lookCapturePath      = exec.LookPath
	runCaptureCommand    = runLinuxCaptureCommand
	runCaptureUserBinary = runLinuxCommandAsUser
)

func capturePlatformDesktop(ctx context.Context, request normalizedCaptureRequest) (platformCapture, error) {
	started := time.Now()
	captureCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	captured, err := captureLinuxGraphicalScreen(captureCtx, request.Method)
	if err != nil {
		return platformCapture{}, err
	}
	return platformCapture{ImagePNG: captured.data, Mechanism: captured.mechanism, CaptureDurationMS: uint64(time.Since(started).Milliseconds()), Warnings: captured.warnings}, nil
}

func captureLinuxGraphicalScreen(ctx context.Context, method string) (linuxCapturedImage, error) {
	session, err := findLinuxGraphicalSession(ctx)
	if err != nil {
		return linuxCapturedImage{}, err
	}
	if session.LockedHint {
		return linuxCapturedImage{}, fmt.Errorf("a sessão gráfica está bloqueada; capture somente após o desbloqueio local")
	}
	candidates := linuxCaptureCandidates(session.Type)
	if method != "" && method != "auto" {
		selected := make([]linuxCaptureCandidate, 0, 1)
		for _, candidate := range candidates {
			if candidate.method == method {
				selected = append(selected, candidate)
			}
		}
		if len(selected) == 0 {
			return linuxCapturedImage{}, fmt.Errorf("o método de captura %s não é aplicável à sessão %s deste dispositivo", method, session.Type)
		}
		candidates = selected
	}
	failures := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.helperMode == "" {
			if _, err := lookCapturePath(candidate.binary); err != nil {
				failures = append(failures, candidate.label+": ferramenta indisponível")
				continue
			}
		}
		output, err := captureWithLinuxCandidate(ctx, session, candidate)
		if err == nil && len(output.data) >= 8 && bytes.Equal(output.data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
			return output, nil
		}
		if err == nil {
			err = errors.New("saída não contém PNG válido")
		}
		failures = append(failures, candidate.label+": "+compactCaptureError(err, 120))
	}
	if len(failures) == 0 {
		failures = append(failures, "nenhum mecanismo de captura gráfica disponível")
	}
	return linuxCapturedImage{}, fmt.Errorf("não foi possível capturar a sessão gráfica %s do usuário %s (%s)", session.Type, session.Username, strings.Join(failures, "; "))
}

type linuxCaptureCandidate struct {
	label      string
	binary     string
	args       []string
	mechanism  string
	fileBased  bool
	helperMode string
	method     string
}

func linuxCaptureCandidates(sessionType string) []linuxCaptureCandidate {
	wayland := []linuxCaptureCandidate{
		{label: "portal-xdg", mechanism: "linux_portal_xdg", helperMode: "portal", method: "portal-xdg"},
		{label: "grim", binary: "grim", args: []string{"-"}, mechanism: "linux_grim", method: "grim"},
		{label: "gnome-screenshot", binary: "gnome-screenshot", mechanism: "linux_gnome_screenshot", fileBased: true, method: "gnome-screenshot"},
		{label: "spectacle", binary: "spectacle", mechanism: "linux_spectacle", fileBased: true, method: "spectacle"},
	}
	x11 := []linuxCaptureCandidate{
		{label: "native-x11", mechanism: "linux_native_x11", helperMode: "x11", method: "native-x11"},
		{label: "import", binary: "import", args: []string{"-window", "root", "png:-"}, mechanism: "linux_imagemagick_import", method: "imagemagick"},
		{label: "magick-import", binary: "magick", args: []string{"import", "-window", "root", "png:-"}, mechanism: "linux_imagemagick_import", method: "imagemagick"},
		{label: "gnome-screenshot", binary: "gnome-screenshot", mechanism: "linux_gnome_screenshot", fileBased: true, method: "gnome-screenshot"},
		{label: "spectacle", binary: "spectacle", mechanism: "linux_spectacle", fileBased: true, method: "spectacle"},
	}
	if sessionType == "wayland" {
		return wayland
	}
	return x11
}

func captureWithLinuxCandidate(ctx context.Context, session linuxGraphicalSession, candidate linuxCaptureCandidate) (linuxCapturedImage, error) {
	args := append([]string(nil), candidate.args...)
	binary := candidate.binary
	if candidate.helperMode != "" {
		executable, err := os.Executable()
		if err != nil {
			return linuxCapturedImage{}, fmt.Errorf("localizar o próprio executável do agente: %w", err)
		}
		binary = executable
		args = []string{"desktop-capture-helper", candidate.helperMode}
	}
	outputPath := ""
	if candidate.fileBased {
		path, err := temporaryCapturePath(session)
		if err != nil {
			return linuxCapturedImage{}, err
		}
		outputPath = path
		defer os.Remove(outputPath)
		switch candidate.binary {
		case "gnome-screenshot":
			args = []string{"-f", outputPath}
		case "spectacle":
			args = []string{"--background", "--nonotify", "--fullscreen", "--output", outputPath}
		default:
			return linuxCapturedImage{}, fmt.Errorf("mecanismo de captura por arquivo desconhecido")
		}
	}
	output := runCaptureUserBinary(ctx, session, binary, args...)
	if output.err != nil {
		return linuxCapturedImage{}, fmt.Errorf("%s", compactCaptureCommandError(output.err, output.stderr))
	}
	if candidate.fileBased {
		data, err := readLinuxCaptureFileAsUser(ctx, session, outputPath)
		if err != nil {
			return linuxCapturedImage{}, err
		}
		return linuxCapturedImage{data: data, mechanism: candidate.mechanism}, nil
	}
	if len(output.stdout) == 0 {
		return linuxCapturedImage{}, fmt.Errorf("captura não produziu imagem")
	}
	return linuxCapturedImage{data: output.stdout, mechanism: candidate.mechanism}, nil
}

// readLinuxCaptureFileAsUser lê o PNG temporário com as credenciais do
// usuário da sessão, nunca como root/serviço. Isso evita que um arquivo ou
// link substituído na pasta temporária do usuário transforme a captura em
// leitura arbitrária de arquivos protegidos do sistema.
func readLinuxCaptureFileAsUser(ctx context.Context, session linuxGraphicalSession, outputPath string) ([]byte, error) {
	output := runCaptureUserBinary(ctx, session, "cat", outputPath)
	if output.err != nil {
		return nil, fmt.Errorf("ler arquivo temporário de captura com as credenciais do usuário: %s", compactCaptureCommandError(output.err, output.stderr))
	}
	if len(output.stdout) == 0 {
		return nil, fmt.Errorf("arquivo temporário de captura está vazio")
	}
	if len(output.stdout) > maxCapturePNGBytes {
		return nil, fmt.Errorf("arquivo temporário de captura excede o limite seguro")
	}
	return output.stdout, nil
}

func temporaryCapturePath(session linuxGraphicalSession) (string, error) {
	account, err := user.Lookup(session.Username)
	if err != nil {
		return "", fmt.Errorf("localizar conta da sessão gráfica: %w", err)
	}
	uid, _, err := linuxCaptureUserIDs(account)
	if err != nil {
		return "", err
	}
	randomBytes := make([]byte, 12)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	runtimeDir := filepath.Join("/run/user", strconv.FormatUint(uint64(uid), 10))
	if stat, err := os.Stat(runtimeDir); err != nil || !stat.IsDir() {
		runtimeDir = os.TempDir()
	}
	return filepath.Join(runtimeDir, "dmc-desktop-capture-"+hex.EncodeToString(randomBytes)+".png"), nil
}

func findLinuxGraphicalSession(ctx context.Context) (linuxGraphicalSession, error) {
	loginctl, err := lookCapturePath("loginctl")
	if err != nil {
		return linuxGraphicalSession{}, fmt.Errorf("loginctl não está disponível para localizar a sessão gráfica")
	}
	stdout, stderr, err := runCaptureCommand(ctx, loginctl, "--no-pager", "list-sessions", "--no-legend")
	if err != nil {
		return linuxGraphicalSession{}, fmt.Errorf("não foi possível listar sessões locais: %s", compactCaptureCommandError(err, stderr))
	}
	ids := parseLinuxCaptureSessionIDs(stdout)
	sessions := make([]linuxGraphicalSession, 0, len(ids))
	for _, id := range ids {
		stdout, _, sessionErr := runCaptureCommand(ctx, loginctl, "--no-pager", "show-session", id, "-p", "Name", "-p", "State", "-p", "Type", "-p", "Class", "-p", "Display", "-p", "LockedHint")
		if sessionErr == nil {
			sessions = append(sessions, parseLinuxCaptureSessionProperties(id, stdout))
		}
	}
	session, ok := chooseLinuxCaptureGraphicalSession(sessions)
	if !ok {
		return linuxGraphicalSession{}, fmt.Errorf("não há sessão gráfica local ativa para capturar")
	}
	return session, nil
}

func parseLinuxCaptureSessionIDs(output string) []string {
	ids := make([]string, 0)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] == "SESSION" {
			continue
		}
		ids = append(ids, fields[0])
		if len(ids) >= 12 {
			break
		}
	}
	return ids
}

func parseLinuxCaptureSessionProperties(sessionID, output string) linuxGraphicalSession {
	properties := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		name, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if found {
			properties[name] = value
		}
	}
	return linuxGraphicalSession{
		ID:         sessionID,
		Username:   strings.TrimSpace(properties["Name"]),
		State:      strings.ToLower(strings.TrimSpace(properties["State"])),
		Type:       strings.ToLower(strings.TrimSpace(properties["Type"])),
		Class:      strings.ToLower(strings.TrimSpace(properties["Class"])),
		Display:    strings.TrimSpace(properties["Display"]),
		LockedHint: strings.EqualFold(strings.TrimSpace(properties["LockedHint"]), "yes") || strings.EqualFold(strings.TrimSpace(properties["LockedHint"]), "true"),
	}
}

func linuxCaptureGraphicalSessionScore(session linuxGraphicalSession) int {
	if session.Username == "" || !strings.HasPrefix(session.Class, "user") {
		return -1
	}
	if session.Type != "x11" && session.Type != "wayland" {
		return -1
	}
	score := 1
	if session.State == "active" || session.State == "online" {
		score += 10
	}
	if session.Display != "" {
		score++
	}
	return score
}

func chooseLinuxCaptureGraphicalSession(sessions []linuxGraphicalSession) (linuxGraphicalSession, bool) {
	bestScore := -1
	var best linuxGraphicalSession
	for _, session := range sessions {
		score := linuxCaptureGraphicalSessionScore(session)
		if score > bestScore {
			bestScore = score
			best = session
		}
	}
	return best, bestScore >= 0
}

func linuxCaptureUserIDs(account *user.User) (uint32, uint32, error) {
	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil {
		return 0, 0, err
	}
	gid, err := strconv.ParseUint(account.Gid, 10, 32)
	if err != nil {
		return 0, 0, err
	}
	return uint32(uid), uint32(gid), nil
}

func linuxCaptureSessionEnvironment(session linuxGraphicalSession, account *user.User) ([]string, error) {
	uid, _, err := linuxCaptureUserIDs(account)
	if err != nil {
		return nil, err
	}
	runtimeDir := filepath.Join("/run/user", strconv.FormatUint(uint64(uid), 10))
	display := session.Display
	if display == "" && session.Type == "x11" {
		display = ":0"
	}
	environment := []string{
		"HOME=" + account.HomeDir,
		"USER=" + account.Username,
		"LOGNAME=" + account.Username,
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"XDG_RUNTIME_DIR=" + runtimeDir,
		"DBUS_SESSION_BUS_ADDRESS=unix:path=" + filepath.Join(runtimeDir, "bus"),
	}
	if session.Type == "wayland" {
		waylandDisplay := display
		if waylandDisplay == "" {
			waylandDisplay = "wayland-0"
		}
		environment = append(environment, "WAYLAND_DISPLAY="+waylandDisplay)
	} else if display != "" {
		environment = append(environment, "DISPLAY="+display)
	}
	for _, candidate := range []string{
		filepath.Join(account.HomeDir, ".Xauthority"),
		filepath.Join(runtimeDir, ".Xauthority"),
		filepath.Join(runtimeDir, "gdm", "Xauthority"),
		filepath.Join(runtimeDir, "sddm-xauth"),
	} {
		if stat, err := os.Stat(candidate); err == nil && !stat.IsDir() {
			environment = append(environment, "XAUTHORITY="+candidate)
			break
		}
	}
	return environment, nil
}

func runLinuxCommandAsUser(ctx context.Context, session linuxGraphicalSession, name string, args ...string) captureCommandOutput {
	account, err := user.Lookup(session.Username)
	if err != nil {
		return captureCommandOutput{err: fmt.Errorf("localizar conta da sessão gráfica: %w", err)}
	}
	uid, gid, err := linuxCaptureUserIDs(account)
	if err != nil {
		return captureCommandOutput{err: fmt.Errorf("identificar credenciais da sessão gráfica: %w", err)}
	}
	binary, err := lookCapturePath(name)
	if err != nil {
		return captureCommandOutput{err: fmt.Errorf("%s não está disponível", name)}
	}
	environment, err := linuxCaptureSessionEnvironment(session, account)
	if err != nil {
		return captureCommandOutput{err: err}
	}
	commandCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	command := exec.CommandContext(commandCtx, binary, args...)
	command.Env = environment
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid}}
	stdout := newLimitedCaptureBuffer(maxCapturePNGBytes)
	var stderr bytes.Buffer
	command.Stdout = stdout
	command.Stderr = &stderr
	err = command.Run()
	if stdout.overflowed() {
		err = fmt.Errorf("saída de captura excede o limite seguro de %d bytes", maxCapturePNGBytes)
	}
	return captureCommandOutput{stdout: stdout.Bytes(), stderr: stderr.String(), err: err}
}

func runLinuxCaptureCommand(ctx context.Context, name string, args ...string) (string, string, error) {
	commandCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	command := exec.CommandContext(commandCtx, name, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	return stdout.String(), stderr.String(), err
}

type limitedCaptureBuffer struct {
	buffer   bytes.Buffer
	limit    int
	overflow bool
}

func newLimitedCaptureBuffer(limit int) *limitedCaptureBuffer {
	return &limitedCaptureBuffer{limit: limit}
}

func (b *limitedCaptureBuffer) Write(data []byte) (int, error) {
	if b.buffer.Len()+len(data) > b.limit {
		remaining := b.limit - b.buffer.Len()
		if remaining > 0 {
			_, _ = b.buffer.Write(data[:remaining])
		}
		b.overflow = true
		return len(data), nil
	}
	return b.buffer.Write(data)
}

func (b *limitedCaptureBuffer) Bytes() []byte {
	return b.buffer.Bytes()
}

func (b *limitedCaptureBuffer) overflowed() bool {
	return b.overflow
}

func compactCaptureCommandError(err error, stderr string) string {
	message := strings.TrimSpace(stderr)
	if message == "" && err != nil {
		message = err.Error()
	}
	if message == "" {
		message = "falha desconhecida"
	}
	return compactCaptureError(errors.New(message), 180)
}

func compactCaptureError(err error, limit int) string {
	if err == nil {
		return "erro desconhecido"
	}
	message := strings.Join(strings.Fields(err.Error()), " ")
	if len([]rune(message)) > limit {
		runes := []rune(message)
		message = string(runes[:limit-1]) + "…"
	}
	return message
}
