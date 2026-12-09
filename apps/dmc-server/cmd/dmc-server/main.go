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
	"syscall"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/database"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/httpapi"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

var version = "0.1.0-dev"

func main() {
	os.Exit(run())
}

func run() int {
	if handled, code := runMaybeWindowsService(); handled {
		return code
	}
	configPath := flag.String("config", "", "caminho do arquivo JSON de configuração")
	showVersion := flag.Bool("version", false, "exibir versão")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runServer(ctx, *configPath)
}

func runServer(ctx context.Context, configPath string) int {
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuração inválida: %v\n", err)
		return 1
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

	api := httpapi.NewServer(cfg, logger, db, storegen.New(db), version)
	go api.LicenseRenewalLoop(ctx)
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
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("encerrar servidor HTTP", "error", err)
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
