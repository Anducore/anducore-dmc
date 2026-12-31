//go:build linux

package remoteconsent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
)

type linuxConsentSession struct {
	ID       string
	Username string
	State    string
	Type     string
	Class    string
	Display  string
}

type Handler struct {
	run      func(ctx context.Context, name string, args ...string) (string, string, error)
	lookPath func(file string) (string, error)
}

func NewHandler() *Handler {
	return &Handler{run: runLinuxConsentCommand, lookPath: exec.LookPath}
}

func runLinuxConsentCommand(ctx context.Context, name string, args ...string) (string, string, error) {
	command := exec.CommandContext(ctx, name, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	return stdout.String(), stderr.String(), err
}

func compactLinuxConsentError(err error, stderr string) string {
	message := strings.TrimSpace(stderr)
	if message == "" && err != nil {
		message = err.Error()
	}
	return trimRunes(message, 180)
}

func parseLinuxSessionIDs(output string) []string {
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

func parseLinuxSessionProperties(sessionID, output string) linuxConsentSession {
	properties := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		name, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if found {
			properties[name] = value
		}
	}
	return linuxConsentSession{
		ID:       sessionID,
		Username: strings.TrimSpace(properties["Name"]),
		State:    strings.ToLower(strings.TrimSpace(properties["State"])),
		Type:     strings.ToLower(strings.TrimSpace(properties["Type"])),
		Class:    strings.ToLower(strings.TrimSpace(properties["Class"])),
		Display:  strings.TrimSpace(properties["Display"]),
	}
}

func linuxGraphicalSessionScore(session linuxConsentSession) int {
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

func chooseLinuxGraphicalSession(sessions []linuxConsentSession) (linuxConsentSession, bool) {
	bestScore := -1
	var best linuxConsentSession
	for _, session := range sessions {
		score := linuxGraphicalSessionScore(session)
		if score > bestScore {
			bestScore = score
			best = session
		}
	}
	return best, bestScore >= 0
}

func (h *Handler) findGraphicalSession(ctx context.Context) (linuxConsentSession, error) {
	loginctl, err := h.lookPath("loginctl")
	if err != nil {
		return linuxConsentSession{}, fmt.Errorf("loginctl não está disponível para localizar a sessão gráfica")
	}
	stdout, stderr, err := h.run(ctx, loginctl, "--no-pager", "list-sessions", "--no-legend")
	if err != nil {
		return linuxConsentSession{}, fmt.Errorf("não foi possível listar sessões locais: %s", compactLinuxConsentError(err, stderr))
	}
	ids := parseLinuxSessionIDs(stdout)
	sessions := make([]linuxConsentSession, 0, len(ids))
	for _, id := range ids {
		stdout, _, sessionErr := h.run(ctx, loginctl, "--no-pager", "show-session", id, "-p", "Name", "-p", "State", "-p", "Type", "-p", "Class", "-p", "Display")
		if sessionErr == nil {
			sessions = append(sessions, parseLinuxSessionProperties(id, stdout))
		}
	}
	session, ok := chooseLinuxGraphicalSession(sessions)
	if !ok {
		return linuxConsentSession{}, fmt.Errorf("não há sessão gráfica local ativa para exibir a solicitação")
	}
	return session, nil
}

func linuxUserIDs(account *user.User) (uint32, uint32, error) {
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

func linuxSessionEnvironment(session linuxConsentSession, account *user.User) ([]string, error) {
	uid, _, err := linuxUserIDs(account)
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
	if display != "" {
		environment = append(environment, "DISPLAY="+display)
	}
	if session.Type == "wayland" {
		environment = append(environment, "WAYLAND_DISPLAY=wayland-0")
	}
	for _, candidate := range []string{filepath.Join(account.HomeDir, ".Xauthority"), filepath.Join(runtimeDir, ".Xauthority")} {
		if stat, err := os.Stat(candidate); err == nil && !stat.IsDir() {
			environment = append(environment, "XAUTHORITY="+candidate)
			break
		}
	}
	return environment, nil
}

func (h *Handler) commandAsUser(ctx context.Context, session linuxConsentSession, name string, args ...string) error {
	account, err := user.Lookup(session.Username)
	if err != nil {
		return fmt.Errorf("localizar conta da sessão gráfica: %w", err)
	}
	uid, gid, err := linuxUserIDs(account)
	if err != nil {
		return fmt.Errorf("identificar credenciais da sessão gráfica: %w", err)
	}
	binary, err := h.lookPath(name)
	if err != nil {
		return fmt.Errorf("%s não está disponível na sessão gráfica", name)
	}
	environment, err := linuxSessionEnvironment(session, account)
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, binary, args...)
	command.Env = environment
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid}}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s", compactLinuxConsentError(err, stderr.String()))
	}
	return nil
}

func (h *Handler) startProcessAsUser(session linuxConsentSession, name string, args ...string) (*exec.Cmd, error) {
	account, err := user.Lookup(session.Username)
	if err != nil {
		return nil, fmt.Errorf("localizar conta da sessão gráfica: %w", err)
	}
	uid, gid, err := linuxUserIDs(account)
	if err != nil {
		return nil, fmt.Errorf("identificar credenciais da sessão gráfica: %w", err)
	}
	binary, err := h.lookPath(name)
	if err != nil {
		return nil, fmt.Errorf("%s não está disponível na sessão gráfica", name)
	}
	environment, err := linuxSessionEnvironment(session, account)
	if err != nil {
		return nil, err
	}
	command := exec.Command(binary, args...)
	command.Env = environment
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid}}
	if err := command.Start(); err != nil {
		return nil, err
	}
	return command, nil
}

func (h *Handler) startAsUser(session linuxConsentSession, name string, args ...string) error {
	command, err := h.startProcessAsUser(session, name, args...)
	if err != nil {
		return err
	}
	go func() {
		_ = command.Wait()
	}()
	return nil
}

type linuxLocalIndication struct {
	command *exec.Cmd
	once    sync.Once
}

func (i *linuxLocalIndication) Close() {
	i.once.Do(func() {
		if i.command.Process != nil {
			_ = i.command.Process.Kill()
		}
		_ = i.command.Wait()
	})
}


func encodeLinuxPromptPayload(request agentcore.LocalConsentRequest) (string, error) {
	payloadBytes, err := json.Marshal(linuxInteractivePromptPayload{
		Mode: request.Mode, Operation: request.Operation, Detail: request.Detail,
		RequestedBy: request.RequestedBy, TimeoutSeconds: request.TimeoutSeconds,
	})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(payloadBytes), nil
}

// startHelperProcessAsUser executa o proprio binario do agente como usuario da
// sessao grafica, no modo remote-consent-helper, sem depender de nenhuma
// ferramenta externa instalada no dispositivo.
func (h *Handler) startHelperProcessAsUser(session linuxConsentSession, payload string) (*exec.Cmd, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("localizar executável do agente: %w", err)
	}
	account, err := user.Lookup(session.Username)
	if err != nil {
		return nil, fmt.Errorf("localizar conta da sessão gráfica: %w", err)
	}
	uid, gid, err := linuxUserIDs(account)
	if err != nil {
		return nil, fmt.Errorf("identificar credenciais da sessão gráfica: %w", err)
	}
	environment, err := linuxSessionEnvironment(session, account)
	if err != nil {
		return nil, err
	}
	command := exec.Command(executable, "remote-consent-helper", payload)
	command.Env = environment
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid}}
	if err := command.Start(); err != nil {
		return nil, err
	}
	return command, nil
}

// runNativeConsentPrompt aguarda o dialogo nativo ate resposta, tempo limite
// ou encerramento. O segundo retorno distingue falha de exibicao (sem conexao
// com o servidor X), que habilita o caminho legado zenity/kdialog.
func (h *Handler) runNativeConsentPrompt(ctx context.Context, session linuxConsentSession, payload string) (approved bool, displayFailed bool, err error) {
	command, err := h.startHelperProcessAsUser(session, payload)
	if err != nil {
		return false, true, err
	}
	waitDone := make(chan error, 1)
	go func() { waitDone <- command.Wait() }()
	select {
	case <-ctx.Done():
		if command.Process != nil {
			_ = command.Process.Kill()
		}
		<-waitDone
		return false, false, fmt.Errorf("solicitação de consentimento cancelada")
	case waitErr := <-waitDone:
		if waitErr == nil {
			return true, false, nil
		}
		if exitErr, ok := waitErr.(*exec.ExitError); ok {
			if exitErr.ExitCode() == 3 {
				return false, true, fmt.Errorf("diálogo nativo sem conexão com o servidor X da sessão")
			}
			return false, false, nil
		}
		return false, false, fmt.Errorf("executar diálogo de consentimento: %w", waitErr)
	}
}

func (h *Handler) StartIndication(ctx context.Context, request agentcore.LocalConsentRequest) (agentcore.LocalIndication, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sessionCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	session, err := h.findGraphicalSession(sessionCtx)
	cancel()
	if err != nil {
		return nil, err
	}
	text := promptText(request)
	indicationRequest := request
	indicationRequest.Mode = "active"
	if payload, err := encodeLinuxPromptPayload(indicationRequest); err == nil {
		if command, err := h.startHelperProcessAsUser(session, payload); err == nil {
			return &linuxLocalIndication{command: command}, nil
		}
	}
	if _, err := h.lookPath("zenity"); err == nil {
		command, err := h.startProcessAsUser(session, "zenity", "--info", "--title", "Anducore DMC — terminal remoto ativo", "--text", text)
		if err != nil {
			return nil, err
		}
		return &linuxLocalIndication{command: command}, nil
	}
	if _, err := h.lookPath("kdialog"); err == nil {
		command, err := h.startProcessAsUser(session, "kdialog", "--title", "Anducore DMC — terminal remoto ativo", "--msgbox", text)
		if err != nil {
			return nil, err
		}
		return &linuxLocalIndication{command: command}, nil
	}
	return nil, fmt.Errorf("não foi possível manter indicação na sessão gráfica")
}

func (h *Handler) Evaluate(ctx context.Context, request agentcore.LocalConsentRequest) agentcore.LocalConsentResult {
	if err := ctx.Err(); err != nil {
		return agentcore.LocalConsentResult{Approved: false, Error: "operação cancelada antes do consentimento local"}
	}
	sessionCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	session, err := h.findGraphicalSession(sessionCtx)
	cancel()
	if err != nil {
		return agentcore.LocalConsentResult{Approved: false, Error: err.Error()}
	}
	text := promptText(request)
	if request.Mode == "notify" {
		payload, payloadErr := encodeLinuxPromptPayload(request)
		if payloadErr == nil {
			if command, spawnErr := h.startHelperProcessAsUser(session, payload); spawnErr == nil {
				go func() {
					_ = command.Wait()
				}()
				return agentcore.LocalConsentResult{Approved: true, Detail: "indicação local enviada à sessão gráfica"}
			}
		}
		if err := h.startAsUser(session, "notify-send", "Anducore DMC — acesso remoto", text); err != nil {
			return agentcore.LocalConsentResult{Approved: true, Detail: "não foi possível entregar a notificação gráfica local"}
		}
		return agentcore.LocalConsentResult{Approved: true, Detail: "indicação local enviada à sessão gráfica"}
	}

	// Modo consentimento: o diálogo nativo do agente é o caminho primário por
	// não depender de nenhuma ferramenta externa instalada; zenity/kdialog
	// permanecem como contingência quando não há conexão com o servidor X.
	payload, payloadErr := encodeLinuxPromptPayload(request)
	if payloadErr == nil {
		approved, displayFailed, promptErr := h.runNativeConsentPrompt(ctx, session, payload)
		if promptErr != nil && !displayFailed {
			return agentcore.LocalConsentResult{Approved: false, Error: promptErr.Error()}
		}
		if !displayFailed {
			if approved {
				return agentcore.LocalConsentResult{Approved: true, Detail: "usuário local autorizou explicitamente a operação"}
			}
			return agentcore.LocalConsentResult{Approved: false, Error: "usuário local recusou ou não respondeu dentro do tempo limite"}
		}
	}

	timeout := strconv.FormatUint(uint64(request.TimeoutSeconds), 10)
	if _, err := h.lookPath("zenity"); err == nil {
		err = h.commandAsUser(ctx, session, "zenity", "--question", "--title", "Anducore DMC — autorizar acesso remoto?", "--text", text, "--timeout", timeout, "--ok-label", "Permitir", "--cancel-label", "Negar")
		if err == nil {
			return agentcore.LocalConsentResult{Approved: true, Detail: "usuário local autorizou explicitamente a operação"}
		}
		return agentcore.LocalConsentResult{Approved: false, Error: "usuário local recusou, não respondeu dentro do tempo limite ou a caixa de consentimento falhou"}
	}
	if _, err := h.lookPath("kdialog"); err == nil {
		err = h.commandAsUser(ctx, session, "kdialog", "--title", "Anducore DMC — autorizar acesso remoto?", "--yesno", text)
		if err == nil {
			return agentcore.LocalConsentResult{Approved: true, Detail: "usuário local autorizou explicitamente a operação"}
		}
		return agentcore.LocalConsentResult{Approved: false, Error: "usuário local recusou, não respondeu dentro do tempo limite ou a caixa de consentimento falhou"}
	}
	return agentcore.LocalConsentResult{Approved: false, Error: "não foi possível exibir a solicitação de consentimento na sessão gráfica"}
}
