package main

import (
	"context"
	"database/sql"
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

	"github.com/anducore/anducore-dmc/apps/portal-api/internal/config"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/email"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/httpapi"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

var version = "0.1.0-dev"

func main() {
	os.Exit(run())
}

func run() int {
	configPath := flag.String("config", "", "caminho do arquivo JSON de configuração")
	showVersion := flag.Bool("version", false, "exibir versão")
	createInternalUser := flag.Bool("create-internal-user", false, "criar usuário administrativo interno e encerrar")
	disableInternalUser := flag.Bool("disable-internal-user", false, "desativar usuário administrativo interno, revogar suas sessões e encerrar")
	internalUserEmail := flag.String("internal-user-email", "", "e-mail do usuário interno alvo")
	internalUserDisplayName := flag.String("internal-user-display-name", "", "nome de exibição do usuário interno a criar")
	internalUserRole := flag.String("internal-user-role", "", "papel do usuário interno a criar: viewer ou operator")
	internalUserPasswordFile := flag.String("internal-user-password-file", "", "arquivo contendo somente a senha inicial do usuário interno")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *createInternalUser && *disableInternalUser {
		fmt.Fprintln(os.Stderr, "use apenas uma operação de usuário interno por execução")
		return 2
	}
	if *createInternalUser {
		return runCreateInternalUser(ctx, *configPath, *internalUserEmail, *internalUserDisplayName, *internalUserRole, *internalUserPasswordFile)
	}
	if *disableInternalUser {
		return runDisableInternalUser(ctx, *configPath, *internalUserEmail)
	}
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
	if err := ensureInternalAdminBootstrap(ctx, cfg, portalStore, logger); err != nil {
		logger.Error("provisionar usuário administrativo interno", "error", err)
		return 1
	}

	emailSender, err := email.NewSender(cfg, logger)
	if err != nil {
		logger.Error("configurar entrega de e-mail", "error", err)
		return 1
	}
	api := httpapi.NewServer(cfg, logger, portalStore, signingKey, publicKey, version, emailSender)
	// Manutenção comercial: aplica downgrades agendados ao fim do ciclo,
	// lembretes de inadimplência (+3d/+7d) e purge de contas após retenção.
	go api.RunMaintenanceLoop(ctx, 15*time.Minute)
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

func runCreateInternalUser(ctx context.Context, configPath, emailAddress, displayName, role, passwordFile string) int {
	emailAddress = strings.ToLower(strings.TrimSpace(emailAddress))
	displayName = strings.TrimSpace(displayName)
	role = strings.TrimSpace(role)
	passwordFile = strings.TrimSpace(passwordFile)
	if emailAddress == "" || !strings.Contains(emailAddress, "@") {
		fmt.Fprintln(os.Stderr, "informe -internal-user-email válido")
		return 2
	}
	if displayName == "" {
		fmt.Fprintln(os.Stderr, "informe -internal-user-display-name")
		return 2
	}
	if role != "viewer" && role != "operator" {
		fmt.Fprintln(os.Stderr, "informe -internal-user-role viewer ou operator")
		return 2
	}
	if passwordFile == "" {
		fmt.Fprintln(os.Stderr, "informe -internal-user-password-file; nunca passe a senha como argumento de linha de comando")
		return 2
	}
	passwordBytes, err := os.ReadFile(passwordFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ler senha inicial do usuário interno: %v\n", err)
		return 1
	}
	password := strings.TrimSpace(string(passwordBytes))
	cfg, _, _, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuração inválida: %v\n", err)
		return 1
	}
	portalStore, err := store.OpenPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "abrir PostgreSQL do portal: %v\n", err)
		return 1
	}
	defer portalStore.Close()
	if _, err := portalStore.GetInternalUserByEmail(ctx, emailAddress); err == nil {
		fmt.Fprintln(os.Stderr, "já existe usuário interno com esse e-mail")
		return 1
	} else if !errors.Is(err, store.ErrNotFound) {
		fmt.Fprintf(os.Stderr, "consultar usuário interno existente: %v\n", err)
		return 1
	}
	passwordHash, err := portalauth.HashPassword(password)
	if err != nil {
		fmt.Fprintf(os.Stderr, "senha inicial inválida: %v\n", err)
		return 1
	}
	userID, err := portalauth.NewID("inu")
	if err != nil {
		fmt.Fprintf(os.Stderr, "gerar id de usuário interno: %v\n", err)
		return 1
	}
	now := time.Now().UnixMilli()
	user := store.InternalUser{
		ID:           userID,
		Email:        emailAddress,
		DisplayName:  displayName,
		PasswordHash: passwordHash,
		Role:         role,
		IsActive:     1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := portalStore.CreateInternalUser(ctx, user); err != nil {
		fmt.Fprintf(os.Stderr, "criar usuário interno: %v\n", err)
		return 1
	}
	auditID, err := portalauth.NewID("aud")
	if err == nil {
		_ = portalStore.CreateAuditEvent(ctx, store.AuditEvent{
			ID:           auditID,
			Action:       "admin.user.provisioned",
			TargetType:   sql.NullString{String: "internal_user", Valid: true},
			TargetID:     sql.NullString{String: user.ID, Valid: true},
			MetadataJSON: fmt.Sprintf(`{"role":%q,"provisioned_by":"cli"}`, role),
			CreatedAt:    now,
		})
	}
	fmt.Printf("usuário interno criado: email=%s role=%s id=%s\n", emailAddress, role, user.ID)
	fmt.Println("orientação: remova o arquivo temporário de senha após o primeiro acesso e conclusão do MFA")
	return 0
}

func runDisableInternalUser(ctx context.Context, configPath, emailAddress string) int {
	emailAddress = strings.ToLower(strings.TrimSpace(emailAddress))
	if emailAddress == "" || !strings.Contains(emailAddress, "@") {
		fmt.Fprintln(os.Stderr, "informe -internal-user-email válido")
		return 2
	}
	cfg, _, _, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuração inválida: %v\n", err)
		return 1
	}
	portalStore, err := store.OpenPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "abrir PostgreSQL do portal: %v\n", err)
		return 1
	}
	defer portalStore.Close()
	user, err := portalStore.GetInternalUserByEmail(ctx, emailAddress)
	if errors.Is(err, store.ErrNotFound) {
		fmt.Fprintln(os.Stderr, "usuário interno não encontrado")
		return 1
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "consultar usuário interno: %v\n", err)
		return 1
	}
	now := time.Now().UnixMilli()
	if err := portalStore.SetInternalUserActive(ctx, user.ID, 0, now); err != nil {
		fmt.Fprintf(os.Stderr, "desativar usuário interno: %v\n", err)
		return 1
	}
	if err := portalStore.DeleteInternalSessionsForUser(ctx, user.ID); err != nil {
		fmt.Fprintf(os.Stderr, "revogar sessões do usuário interno: %v\n", err)
		return 1
	}
	auditID, err := portalauth.NewID("aud")
	if err == nil {
		_ = portalStore.CreateAuditEvent(ctx, store.AuditEvent{
			ID:           auditID,
			Action:       "admin.user.disabled",
			TargetType:   sql.NullString{String: "internal_user", Valid: true},
			TargetID:     sql.NullString{String: user.ID, Valid: true},
			MetadataJSON: `{"disabled_by":"cli","sessions_revoked":true}`,
			CreatedAt:    now,
		})
	}
	fmt.Printf("usuário interno desativado e sessões revogadas: email=%s id=%s\n", emailAddress, user.ID)
	return 0
}

func ensureInternalAdminBootstrap(ctx context.Context, cfg config.Config, portalStore store.Store, logger *slog.Logger) error {
	count, err := portalStore.CountInternalUsers(ctx)
	if err != nil {
		return fmt.Errorf("contar usuários internos: %w", err)
	}
	emailAddress := strings.ToLower(strings.TrimSpace(cfg.InternalAdminBootstrapEmail))
	if emailAddress == "" {
		if count == 0 {
			logger.Warn("painel administrativo interno sem usuários; configure o bootstrap inicial antes do primeiro acesso")
		}
		return nil
	}
	if count > 0 {
		logger.Warn("bootstrap de usuário interno configurado, mas já existem usuários internos; remova a senha bootstrap da configuração")
		return nil
	}
	password, err := cfg.InternalAdminBootstrapPasswordValue()
	if err != nil {
		return fmt.Errorf("ler senha bootstrap interna: %w", err)
	}
	passwordHash, err := portalauth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("senha bootstrap interna inválida: %w", err)
	}
	displayName := strings.TrimSpace(cfg.InternalAdminBootstrapDisplayName)
	if displayName == "" {
		displayName = "Administração Anducore"
	}
	userID, err := portalauth.NewID("inu")
	if err != nil {
		return fmt.Errorf("gerar id de usuário interno: %w", err)
	}
	now := time.Now().UnixMilli()
	user := store.InternalUser{
		ID:           userID,
		Email:        emailAddress,
		DisplayName:  displayName,
		PasswordHash: passwordHash,
		Role:         "operator",
		IsActive:     1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := portalStore.CreateInternalUser(ctx, user); err != nil {
		return fmt.Errorf("criar usuário interno bootstrap: %w", err)
	}
	auditID, err := portalauth.NewID("aud")
	if err == nil {
		_ = portalStore.CreateAuditEvent(ctx, store.AuditEvent{
			ID:                  auditID,
			ActorInternalUserID: sql.NullString{String: user.ID, Valid: true},
			Action:              "admin.user.bootstrapped",
			TargetType:          sql.NullString{String: "internal_user", Valid: true},
			TargetID:            sql.NullString{String: user.ID, Valid: true},
			MetadataJSON:        `{"role":"operator"}`,
			CreatedAt:           now,
		})
	}
	logger.Info("usuário administrativo interno bootstrap criado", "email", emailAddress, "role", "operator")
	return nil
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
