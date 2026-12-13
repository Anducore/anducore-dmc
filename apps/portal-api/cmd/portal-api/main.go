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
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/config"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/email"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/httpapi"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

var version = "0.1.0-dev"

func main() {
	os.Exit(run())
}

func run() int {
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
	cfg, signingKey, publicKey, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuração inválida: %v\n", err)
		return 1
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLogLevel(cfg.LogLevel)}))
	if cfg.PaddleEnabled() {
		apiKey, keyErr := cfg.PaddleAPIKeyValue()
		webhookSecret, webhookErr := cfg.PaddleWebhookSecretValue()
		missingPrices := make([]string, 0)
		for key, priceID := range cfg.PaddlePriceIDs() {
			if strings.TrimSpace(priceID) == "" {
				missingPrices = append(missingPrices, key)
			}
		}
		sort.Strings(missingPrices)
		if keyErr != nil || webhookErr != nil || apiKey == "" || webhookSecret == "" || strings.TrimSpace(cfg.PaddleClientToken) == "" || len(missingPrices) > 0 {
			logger.Error("configuração Paddle incompleta", "api_key_error", keyErr, "webhook_secret_error", webhookErr, "api_key_configured", apiKey != "", "webhook_secret_configured", webhookSecret != "", "client_token_configured", strings.TrimSpace(cfg.PaddleClientToken) != "", "missing_price_ids", missingPrices)
			return 1
		}
	}
	portalStore, err := store.OpenPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("abrir PostgreSQL do portal", "error", err)
		return 1
	}
	defer portalStore.Close()

	emailSender, err := email.NewSender(cfg, logger)
	if err != nil {
		logger.Error("configurar entrega de e-mail", "error", err)
		return 1
	}
	api := httpapi.NewServer(cfg, logger, portalStore, signingKey, publicKey, version, emailSender)
	server := &http.Server{
		Addr:              cfg.HTTPAddress,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      15 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		logger.Info("portal-api iniciado", "address", cfg.HTTPAddress, "environment", cfg.Environment)
		errCh <- server.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("portal-api terminou com erro", "error", err)
			return 1
		}
		return 0
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("encerrar portal-api", "error", err)
			return 1
		}
		logger.Info("portal-api encerrado")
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
