package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	dmbackup "github.com/superard/anducore-dmc/apps/dmc-server/internal/backup"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/database"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/httpapi"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

var version = "0.1.0-dev"
var updatePublicKey = ""
var licensePublicKey = ""

// contractVersion é a versão contratual do EULA exibida pelo instalador que
// empacotou este binário; injetada via -ldflags -X main.contractVersion=...
// vazia em builds de desenvolvimento.
var contractVersion = ""

func main() {
	os.Exit(run())
}

func run() int {
	if handled, code := runMaybeWindowsService(); handled {
		return code
	}
	configPath := flag.String("config", "", "caminho do arquivo JSON de configuração")
	showVersion := flag.Bool("version", false, "exibir versão")
	restoreBackupPath := flag.String("restore-backup", "", "restaurar arquivo .dmcbackup no banco configurado e encerrar")
	restoreKeyFile := flag.String("restore-key-file", "", "arquivo contendo a senha do backup informado em -restore-backup")
	restoreConfirm := flag.String("restore-confirm", "", "confirmação textual obrigatória para restauração manual; use RESTAURAR")
	applyServerUpdateHelper := flag.String("apply-server-update-helper", "", "modo interno do helper systemd de atualização do servidor Linux")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return 0
	}
	if handled, code := runMaybeServerUpdateHelper(*configPath, *applyServerUpdateHelper); handled {
		return code
	}
	if *restoreBackupPath != "" {
		return runBackupRestore(*configPath, *restoreBackupPath, *restoreKeyFile, *restoreConfirm)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runServer(ctx, *configPath)
}

func runBackupRestore(configPath, backupPath, keyFile, confirmation string) int {
	if confirmation != "RESTAURAR" {
		fmt.Fprintln(os.Stderr, "restauração recusada: informe -restore-confirm RESTAURAR para confirmar a substituição do banco atual")
		return 2
	}
	if keyFile == "" {
		fmt.Fprintln(os.Stderr, "informe -restore-key-file com o arquivo .key correspondente ao backup")
		return 2
	}
	keyBytes, err := os.ReadFile(keyFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ler senha do backup: %v\n", err)
		return 1
	}
	passphrase := strings.TrimSpace(string(keyBytes))
	if passphrase == "" {
		fmt.Fprintln(os.Stderr, "arquivo de senha do backup está vazio")
		return 1
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuração inválida: %v\n", err)
		return 1
	}
	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "abrir banco de dados: %v\n", err)
		return 1
	}
	defer db.Close()
	backupFile, err := os.Open(backupPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "abrir backup: %v\n", err)
		return 1
	}
	defer backupFile.Close()
	supportedMigrations, err := database.KnownMigrationVersions()
	if err != nil {
		fmt.Fprintf(os.Stderr, "listar migrações suportadas: %v\n", err)
		return 1
	}
	verification, err := dmbackup.Restore(context.Background(), db, passphrase, backupFile, supportedMigrations, database.Migrate)
	if err != nil {
		fmt.Fprintf(os.Stderr, "restauração falhou: %v\n", err)
		return 1
	}
	fmt.Printf("backup restaurado e verificado; versão original do servidor: %s; banco: %d bytes\n", verification.Manifest.ServerVersion, verification.DatabaseSizeBytes)
	return 0
}

func runServer(ctx context.Context, configPath string) int {
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuração inválida: %v\n", err)
		return 1
	}
	if cfg.UpdatePublicKey == "" {
		cfg.UpdatePublicKey = updatePublicKey
	}
	if cfg.LicensePublicKey == "" {
		cfg.LicensePublicKey = licensePublicKey
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLogLevel(cfg.LogLevel)}))
	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		logger.Error("abrir banco de dados", "error", err)
		return 1
	}
	defer db.Close()

	if err := database.Migrate(ctx, db); err != nil {
		logger.Error("aplicar migrações", "error", err)
		return 1
	}

	serverCtx, shutdownServer := context.WithCancel(ctx)
	httpapi.SetBundledContractVersion(contractVersion)
	api := httpapi.NewServer(cfg, logger, db, storegen.New(db), version)
	api.SetServerRestartHooks(httpapi.ServerRestartHooks{
		Supported: serviceRestartSupported(),
		Prepare:   prepareServiceRestart,
		Shutdown:  shutdownServer,
	})
	api.ReconcileDevicePresence(ctx)
	api.ReconcileInterruptedDeployments(ctx)
	api.ReconcileInterruptedFileTransfers(ctx)
	api.ReconcileInterruptedFileCopyJobs(ctx)
	api.ReconcileInterruptedFileDeleteJobs(ctx)
	go api.FileTransferQueueLoop(serverCtx)
	go api.FileCopyJobLoop(serverCtx)
	go api.FileDeleteJobLoop(serverCtx)
	go api.LicenseRenewalLoop(serverCtx)
	go api.ServerUpdateCheckLoop(serverCtx)
	server := &http.Server{
		Addr:              cfg.HTTPAddress,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("servidor DMC iniciado", "address", cfg.HTTPAddress, "environment", cfg.Environment)
		errCh <- server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("servidor HTTP terminou com erro", "error", err)
			return 1
		}
		return 0
	case <-serverCtx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdownErr := server.Shutdown(shutdownCtx)
		api.CloseAgentSessions(5 * time.Second)
		if shutdownErr != nil {
			logger.Error("encerrar servidor HTTP", "error", shutdownErr)
			return 1
		}
		logger.Info("servidor DMC encerrado")
		return 0
	}
}

func parseLogLevel(value string) slog.Level {
	switch value {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
