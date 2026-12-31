package httpapi

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/artifacts"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/billing"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/config"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/email"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

type Server struct {
	cfg                config.Config
	logger             *slog.Logger
	store              store.Store
	signingKey         ed25519.PrivateKey
	publicKey          ed25519.PublicKey
	version            string
	emailSender        email.Sender
	artifacts          *artifacts.Manager
	payments           billing.PaymentProvider
	supportLimiter     *slidingRateLimiter
	promoRedeemLimiter *slidingRateLimiter
	attachmentLimiter  *slidingRateLimiter
}

func NewServer(cfg config.Config, logger *slog.Logger, store store.Store, signingKey ed25519.PrivateKey, publicKey ed25519.PublicKey, version string, senders ...email.Sender) *Server {
	if version == "" {
		version = "dev"
	}
	var sender email.Sender
	if len(senders) > 0 {
		sender = senders[0]
	} else {
		sender = email.DisabledSender()
	}
	var payments billing.PaymentProvider
	if cfg.PaddleEnabled() {
		apiKey, err := cfg.PaddleAPIKeyValue()
		if err != nil {
			logger.Error("ler chave API Paddle", "error", err)
		} else {
			payments = billing.NewPaddleClient(cfg.PaddleBaseURL(), apiKey, cfg.PaddlePriceIDs())
		}
	}
	return &Server{cfg: cfg, logger: logger, store: store, signingKey: signingKey, publicKey: publicKey, version: version, emailSender: sender, artifacts: artifacts.NewManager(cfg.ArtifactsDir), payments: payments, supportLimiter: newSlidingRateLimiter(supportMaxPerIPPerHour, supportMaxGlobalPerHour), promoRedeemLimiter: newSlidingRateLimiter(promoRedeemMaxPerAccountPerHour, promoRedeemMaxGlobalPerHour), attachmentLimiter: newSlidingRateLimiter(ticketUploadsPerKeyPerHour, ticketUploadsGlobalPerHour)}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(timeoutExceptArtifactDownloads(30 * time.Second))
	r.Use(securityHeaders)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", s.handleHealth)
		r.Get("/licensing/public-key", s.handleLicensingPublicKey)
		r.Post("/installations/activate", s.handleActivateInstallation)
		r.Post("/licenses/renew", s.handleRenewLicense)
		r.Get("/server-updates/latest", s.handleLatestServerUpdate)
		r.Get("/server-updates/artifacts/{artifactID}/download", s.handleDownloadServerUpdateArtifact)
		r.Post("/billing/webhooks/paddle", s.handlePaddleWebhook)
		r.Get("/billing/checkout-config", s.handleBillingCheckoutConfig)
		r.Get("/contracts/{contract}", s.handleContractIndex)
		r.Get("/contracts/{contract}/versions/{version}", s.handleContractVersion)
		r.Post("/support/requests", s.handleSupportRequest)

		r.Group(func(r chi.Router) {
			r.Use(csrfProtection)
			// Anexos de suporte: cookie de cliente OU de usuário interno —
			// a autenticação é resolvida dentro dos handlers.
			r.Post("/support/attachments", s.handleUploadSupportAttachment)
			r.Get("/support/attachments/{attachmentID}", s.handleGetSupportAttachment)
			r.Post("/accounts/signup", s.handleSignup)
			r.Post("/accounts/email-verifications/confirm", s.handleConfirmEmailVerification)
			r.Post("/accounts/password-resets", s.handleRequestPasswordReset)
			r.Post("/accounts/password-resets/confirm", s.handleConfirmPasswordReset)
			r.Route("/auth", func(r chi.Router) {
				r.Post("/login", s.handleLogin)
				r.With(s.requireSession(false)).Post("/logout", s.handleLogout)
				r.With(s.requireSession(false)).Get("/session", s.handleSession)
				r.With(s.requireSession(false)).Post("/mfa/setup/start", s.handleMFASetupStart)
				r.With(s.requireSession(false)).Post("/mfa/setup/verify", s.handleMFASetupVerify)
				r.With(s.requireSession(false)).Post("/mfa/verify", s.handleMFAVerifySession)
				r.With(s.requireSession(false)).Post("/email-verifications", s.handleRequestEmailVerification)
			})
			r.Route("/admin", func(r chi.Router) {
				r.Post("/auth/login", s.handleInternalLogin)
				r.With(s.requireInternalSession(false)).Post("/auth/logout", s.handleInternalLogout)
				r.With(s.requireInternalSession(false)).Get("/auth/session", s.handleInternalSession)
				r.With(s.requireInternalSession(false)).Post("/auth/mfa/setup/start", s.handleInternalMFASetupStart)
				r.With(s.requireInternalSession(false)).Post("/auth/mfa/setup/verify", s.handleInternalMFASetupVerify)
				r.With(s.requireInternalSession(false)).Post("/auth/mfa/verify", s.handleInternalMFAVerifySession)
				r.Group(func(r chi.Router) {
					r.Use(s.requireInternalSession(true))
					r.Get("/accounts", s.handleAdminSearchAccounts)
					r.Get("/accounts/{accountID}", s.handleAdminGetAccount)
					r.Get("/installations", s.handleAdminSearchInstallations)
					r.Get("/installations/{installationID}", s.handleAdminGetInstallation)
					r.Post("/installations/{installationID}/revoke", s.handleAdminRevokeInstallation)
					r.Get("/backup/status", s.handleAdminBackupStatus)
					r.Post("/backup/run", s.handleAdminBackupRun)
					r.Post("/promo-keys", s.handleAdminCreatePromoKeys)
					r.Get("/promo-keys", s.handleAdminListPromoKeys)
					r.Post("/promo-keys/{keyID}/revoke", s.handleAdminRevokePromoKey)
					r.Get("/metrics", s.handleAdminMetrics)
					r.Get("/abuse-signals", s.handleAdminAbuseSignals)
					r.Get("/accounts/{accountID}/notes", s.handleAdminListSupportNotes)
					r.Post("/accounts/{accountID}/notes", s.handleAdminCreateSupportNote)
					r.Get("/support/tickets", s.handleAdminListSupportTickets)
					r.Get("/support/tickets/{ticketID}", s.handleAdminGetSupportTicket)
					r.Post("/support/tickets/{ticketID}/messages", s.handleAdminCreateTicketMessage)
					r.Patch("/support/tickets/{ticketID}", s.handleAdminUpdateTicket)
					r.Get("/support/stats", s.handleAdminSupportStats)
					r.Get("/webhooks", s.handleAdminListWebhookEvents)
					r.Post("/webhooks/{eventID}/reprocess", s.handleAdminReprocessWebhook)
				})
			})
			r.Group(func(r chi.Router) {
				r.Use(s.requireSession(true))
				r.Get("/accounts/me", s.handleAccountMe)
				r.Put("/accounts/me/language", s.handleUpdateAccountLanguage)
				r.Get("/accounts/me/export", s.handleExportAccount)
				r.Post("/accounts/me/deletion", s.handleRequestAccountDeletion)
				r.Post("/accounts/me/trusted-browsers/revoke", s.handleRevokeTrustedBrowsers)
				r.Post("/activation-codes", s.handleCreateActivationCode)
				r.Get("/activation-codes", s.handleListActivationCodes)
				r.Get("/installations", s.handleListInstallations)
				r.Get("/downloads", s.handleListDownloadArtifacts)
				r.Get("/billing/catalog", s.handleBillingCatalog)
				r.Get("/billing/overview", s.handleBillingOverview)
				r.Post("/billing/checkouts", s.handleCreateBillingCheckout)
				r.Post("/billing/subscriptions/{subscriptionID}/cancel", s.handleCancelBillingSubscription)
				r.Post("/billing/subscriptions/{subscriptionID}/change", s.handleChangeBillingSubscription)
				r.Post("/billing/subscriptions/{subscriptionID}/change/cancel", s.handleCancelScheduledSubscriptionChange)
				r.Get("/billing/payments", s.handleBillingPayments)
				r.Get("/billing/payments/{transactionID}/invoice", s.handleBillingPaymentInvoice)
				r.Get("/downloads/{artifactID}/file", s.handleDownloadArtifactFile)
				r.Post("/installations/{installationID}/revoke", s.handleRevokeInstallation)
				r.Post("/installations/{installationID}/migrate", s.handleMigrateInstallation)
				r.Post("/promo-keys/redeem", s.handleRedeemPromoKey)
				r.Get("/promo-grants", s.handleListPromoGrants)
				r.Post("/support/tickets", s.handleCreateSupportTicket)
				r.Get("/support/tickets", s.handleListSupportTickets)
				r.Get("/support/tickets/{ticketID}", s.handleGetSupportTicket)
				r.Post("/support/tickets/{ticketID}/messages", s.handleCreateTicketMessage)
				r.Post("/support/tickets/{ticketID}/close", s.handleCloseTicket)
			})
		})
	})
	return r
}

func timeoutExceptArtifactDownloads(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		limited := middleware.Timeout(timeout)(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			artifactDownload := strings.HasPrefix(r.URL.Path, "/api/v1/downloads/") && strings.HasSuffix(r.URL.Path, "/file")
			serverUpdateDownload := strings.HasPrefix(r.URL.Path, "/api/v1/server-updates/artifacts/") && strings.HasSuffix(r.URL.Path, "/download")
			if artifactDownload || serverUpdateDownload {
				next.ServeHTTP(w, r)
				return
			}
			limited.ServeHTTP(w, r)
		})
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func csrfProtection(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("X-DMC-Requested-With") != "XMLHttpRequest" {
			writeError(w, http.StatusForbidden, "csrf_rejected", "cabeçalho de proteção CSRF ausente")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.version,
	})
}

func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func nullString(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func (s *Server) audit(ctx context.Context, actorAccountID sql.NullString, action, targetType, targetID string, metadata map[string]any, ip string) {
	s.writeAuditEvent(ctx, actorAccountID, sql.NullString{}, action, targetType, targetID, metadata, ip)
}

func (s *Server) auditInternal(ctx context.Context, actorInternalUserID sql.NullString, action, targetType, targetID string, metadata map[string]any, ip string) {
	s.writeAuditEvent(ctx, sql.NullString{}, actorInternalUserID, action, targetType, targetID, metadata, ip)
}

func (s *Server) writeAuditEvent(ctx context.Context, actorAccountID, actorInternalUserID sql.NullString, action, targetType, targetID string, metadata map[string]any, ip string) {
	if metadata == nil {
		metadata = map[string]any{}
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		encoded = []byte("{}")
	}
	id, err := portalauth.NewID("aud")
	if err != nil {
		s.logger.Error("gerar id de auditoria do portal", "error", err)
		return
	}
	err = s.store.CreateAuditEvent(ctx, store.AuditEvent{
		ID:                  id,
		ActorAccountID:      actorAccountID,
		ActorInternalUserID: actorInternalUserID,
		Action:              action,
		TargetType:          nullString(targetType),
		TargetID:            nullString(targetID),
		MetadataJSON:        string(encoded),
		IP:                  nullString(ip),
		CreatedAt:           time.Now().UnixMilli(),
	})
	if err != nil {
		s.logger.Error("registrar auditoria do portal", "action", action, "error", err)
	}
}
