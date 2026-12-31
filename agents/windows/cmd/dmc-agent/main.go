package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	"github.com/superard/anducore-dmc/agents/shared/desktopcapture"
	"github.com/superard/anducore-dmc/agents/shared/devicelock"
	"github.com/superard/anducore-dmc/agents/shared/inventory"
	"github.com/superard/anducore-dmc/agents/shared/logs"
	"github.com/superard/anducore-dmc/agents/shared/remoteconsent"
	"github.com/superard/anducore-dmc/agents/shared/uninstallprot"
	"github.com/superard/anducore-dmc/agents/windows/agent/commands"
	"github.com/superard/anducore-dmc/agents/windows/agent/terminal"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

var version = "0.1.0-dev"
var updatePublicKey = ""

// reportArch sobrescreve a arquitetura reportada no hello/enrollment
// (default runtime.GOARCH). Builds de sabor, como o agente legado NT 6.x,
// injetam o domínio de atualização próprio via -X (ex.: x64-legacy) para que
// o servidor nunca lhes ofereça o binário moderno — ver ADR 0007.
var reportArch = ""

func reportedOSArch() string {
	if reportArch != "" {
		return reportArch
	}
	return runtime.GOARCH
}

// expectedUpdateArch é o domínio de atualização do sabor: espelha a
// normalização do servidor (amd64/x86_64→x64 no Windows) para o agente
// moderno e o marcador injetado para o legado.
func expectedUpdateArch() string {
	if reportArch != "" {
		return reportArch
	}
	switch strings.ToLower(runtime.GOARCH) {
	case "", "amd64", "x86_64":
		return "x64"
	default:
		return strings.ToLower(runtime.GOARCH)
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "lock-workstation-helper" {
		os.Exit(devicelock.RunSessionLockHelper())
	}
	if len(os.Args) > 1 && os.Args[1] == "remote-consent-helper" {
		os.Exit(remoteconsent.RunInteractiveHelper(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "desktop-capture-helper" {
		os.Exit(desktopcapture.RunDesktopCaptureHelper(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "desktop-stream-helper" {
		os.Exit(desktopcapture.RunDesktopStreamHelper(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "desktop-session-helper" {
		os.Exit(desktopcapture.RunDesktopSessionHelper(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "uninstall-guard" {
		os.Exit(uninstallprot.RunUninstallGuard(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "uninstall-prompt" {
		os.Exit(uninstallprot.RunUninstallPrompt())
	}
	if handled, code := runMaybeWindowsService(); handled {
		os.Exit(code)
	}
	os.Exit(runCLI())
}

func runCLI() int {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Println(version)
		return 0
	}
	command := "run"
	args := os.Args[1:]
	if len(args) > 0 && (args[0] == "run" || args[0] == "enroll") {
		command = args[0]
		args = args[1:]
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	configPath := flags.String("config", agentcore.DefaultConfigPath(), "caminho da configuração do agente")
	serverURL := flags.String("server-url", "", "URL do servidor DMC para enrollment")
	enrollmentCode := flags.String("code", "", "código de ativação para enrollment")
	allowInsecureHTTP := flags.Bool("allow-insecure-http", false, "permite HTTP somente para laboratório/desenvolvimento")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	switch command {
	case "enroll":
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cfg := loadOrInitialConfig(*configPath)
		if *serverURL != "" {
			cfg.ServerURL = *serverURL
		}
		if *enrollmentCode != "" {
			cfg.EnrollmentCode = *enrollmentCode
		}
		if *allowInsecureHTTP {
			cfg.AllowInsecureHTTP = true
		}
		cfg, result, err := agentcore.Enroll(ctx, *configPath, cfg, currentSystemInfo(), version)
		if err != nil {
			fmt.Fprintf(os.Stderr, "enrollment falhou: %v\n", err)
			return 1
		}
		fmt.Printf("dispositivo registrado: %s (%s)\n", result.DeviceID, result.Status)
		_ = cfg
		return 0
	case "run":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := runAgent(ctx, *configPath); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(os.Stderr, "agente terminou com erro: %v\n", err)
			return 1
		}
		return 0
	default:
		fmt.Fprintf(os.Stderr, "comando não suportado: %s\n", command)
		return 2
	}
}

func loadOrInitialConfig(path string) agentcore.Config {
	cfg, err := agentcore.LoadConfig(path)
	if err == nil {
		return cfg
	}
	return agentcore.Config{}
}

func loadServiceConfig(configPath string) (agentcore.Config, error) {
	cfg, err := agentcore.LoadConfig(configPath)
	if err != nil {
		cfg = agentcore.Config{}
	}
	applyRegistryEnrollment(&cfg)
	return cfg, err
}

func runAgent(ctx context.Context, configPath string) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := loadServiceConfig(configPath)
	// Um agente sem configuração nenhuma não deve encerrar: se o processo morre,
	// o Windows Installer interpreta a falha de start do serviço como fatal e
	// reverte a instalação inteira (erro 1920/1603). O comportamento correto de
	// um agente de gerenciamento é permanecer ativo aguardando configuração —
	// por arquivo, por registro de enrollment ou por edição posterior — e
	// recarregá-la periodicamente.
	for cfg.ServerURL == "" {
		if err != nil {
			logger.Warn("agente sem configuração; aguardando configuração válida", "error", err, "retry_in", "15s")
		} else {
			logger.Warn("agente sem server_url; aguardando configuração", "retry_in", "15s")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(15 * time.Second):
		}
		cfg, err = loadServiceConfig(configPath)
	}
	info := currentSystemInfo()
	telemetryCollector := inventory.NewCollector()
	terminalManager := terminal.NewManager()
	operationHandlers := agentcore.OperationHandlers{Terminal: terminalManager, ExecuteCommand: commands.Execute, Files: agentcore.NewFileManager(), Logs: logs.NewPlatformQuerier(), DeviceLock: devicelock.NewController(), DesktopCapture: desktopcapture.NewCapturer(), DesktopStream: desktopStreamHandlerAdapter{streamer: desktopcapture.NewDesktopStreamer()}, LocalConsent: remoteconsent.NewHandler()}
	if startupPrograms, ok := telemetryCollector.(agentcore.StartupProgramHandler); ok {
		operationHandlers.StartupPrograms = startupPrograms
	}
	if _, err := agentcore.ValidateServerURL(cfg.ServerURL, cfg.AllowInsecureHTTP); err != nil {
		return err
	}

	enrollmentRetryDelay := 10 * time.Second
	for {
		if cfg.DeviceID == "" {
			cfg, err = loadServiceConfig(configPath)
		}
		if cfg.DeviceID == "" {
			if cfg.EnrollmentCode == "" {
				return errors.New("agente não registrado; execute enrollment ou configure enrollment_code")
			}
			enrollCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			var result agentcore.EnrollmentResult
			cfg, result, err = agentcore.Enroll(enrollCtx, configPath, cfg, info, version)
			cancel()
			if err != nil {
				logger.Warn("autorregistro falhou; nova tentativa em breve", "error", err, "retry_in", enrollmentRetryDelay.String())
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(enrollmentRetryDelay):
				}
				enrollmentRetryDelay *= 2
				if enrollmentRetryDelay > time.Minute {
					enrollmentRetryDelay = time.Minute
				}
				continue
			}
			enrollmentRetryDelay = 10 * time.Second
			logger.Info("autorregistro concluído", "device_id", result.DeviceID, "status", result.Status)
		}
		clearRegistryEnrollment()

		err := agentcore.ConnectAndServeWithOperations(ctx, cfg, info, version, newPlatformUpdateHandler(cfg), telemetryCollector, operationHandlers)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, agentcore.ErrDeviceRemoved) {
			logger.Warn("dispositivo removido no servidor; apagando identidade e estado local do agente")
			if removeErr := agentcore.RemoveLocalState(configPath); removeErr != nil {
				logger.Warn("falha ao apagar estado local do agente", "error", removeErr)
			}
			clearRegistryBootstrap()
			return nil
		}
		logger.Warn("conexão perdida; nova tentativa em breve", "error", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
		}
	}
}

func fallbackSystemInfo() agentcore.SystemInfo {
	hostname, _ := os.Hostname()
	return agentcore.SystemInfo{Hostname: hostname, OSType: runtime.GOOS, OSVersion: runtime.GOOS, OSArch: reportedOSArch()}
}

// desktopStreamHandlerAdapter adapta o streamer de desktop ao handler do
// agentcore. As interfaces de reporter são estruturalmente idênticas nos dois
// pacotes, então o repasse é direto.
type desktopStreamHandlerAdapter struct {
	streamer *desktopcapture.DesktopStreamer
}

func (a desktopStreamHandlerAdapter) StartStream(ctx context.Context, request *agentv1.DesktopStreamStart, reporter agentcore.DesktopStreamReporter) error {
	return a.streamer.StartStream(ctx, request, reporter)
}

func (a desktopStreamHandlerAdapter) UpdateStream(request *agentv1.DesktopStreamUpdate) {
	a.streamer.UpdateStream(request)
}

func (a desktopStreamHandlerAdapter) SendInputEvent(event *agentv1.DesktopInputEvent) {
	a.streamer.SendInputEvent(event)
}

func (a desktopStreamHandlerAdapter) StopStream(streamID, reason string) {
	a.streamer.StopStream(streamID, reason)
}
