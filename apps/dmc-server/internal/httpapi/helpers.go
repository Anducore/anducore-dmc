package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"time"

	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

func nullString(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func nullInt64(value int64, valid bool) sql.NullInt64 {
	if !valid {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: value, Valid: true}
}

func (s *Server) audit(ctx context.Context, actorUserID sql.NullString, action, targetType, targetID string, metadata map[string]any, ip string) {
	if metadata == nil {
		metadata = map[string]any{}
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		encoded = []byte("{}")
	}
	id, err := auth.NewID("aud")
	if err != nil {
		s.logger.Error("gerar id de auditoria", "error", err)
		return
	}
	err = s.queries.CreateAuditEvent(ctx, storegen.CreateAuditEventParams{
		ID:           id,
		ActorUserID:  actorUserID,
		Action:       action,
		TargetType:   nullString(targetType),
		TargetID:     nullString(targetID),
		MetadataJson: string(encoded),
		Ip:           nullString(ip),
		CreatedAt:    time.Now().UnixMilli(),
	})
	if err != nil {
		s.logger.Error("registrar evento de auditoria", "action", action, "error", err)
	}
}

func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

type userResponse struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totp_enabled"`
	IsActive    bool   `json:"is_active"`
	LastLoginAt int64  `json:"last_login_at,omitempty"`
	CreatedAt   int64  `json:"created_at"`
}

func newUserResponse(user storegen.User) userResponse {
	return userResponse{
		ID:          user.ID,
		Username:    user.Username,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		Role:        user.Role,
		TOTPEnabled: user.TotpEnabled == 1,
		IsActive:    user.IsActive == 1,
		LastLoginAt: user.LastLoginAt.Int64,
		CreatedAt:   user.CreatedAt,
	}
}
