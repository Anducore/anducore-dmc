package httpapi

import (
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

type Server struct {
	cfg     config.Config
	logger  *slog.Logger
	db      *sql.DB
	queries *storegen.Queries
}

func NewServer(cfg config.Config, logger *slog.Logger, db *sql.DB, queries *storegen.Queries) *Server {
	return &Server{cfg: cfg, logger: logger, db: db, queries: queries}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(securityHeaders)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(csrfProtection)
		r.Get("/health", s.handleHealth)

		r.Get("/bootstrap/status", s.handleBootstrapStatus)
		r.Post("/bootstrap/admin", s.handleBootstrapAdmin)

		r.Route("/auth", func(r chi.Router) {
			r.Post("/login", s.handleLogin)
			r.With(s.requireSession(false)).Post("/logout", s.handleLogout)
			r.With(s.requireSession(false)).Get("/session", s.handleSession)
			r.With(s.requireSession(false)).Post("/mfa/setup/start", s.handleMFASetupStart)
			r.With(s.requireSession(false)).Post("/mfa/setup/verify", s.handleMFASetupVerify)
			r.With(s.requireSession(false)).Post("/mfa/verify", s.handleMFAVerifySession)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireSession(true))
			r.Get("/users/me", s.handleUsersMe)
			r.Get("/devices", s.handleListDevices)
			r.With(s.requireRole("admin")).Get("/audit-events", s.handleListAuditEvents)
		})
	})

	return r
}
