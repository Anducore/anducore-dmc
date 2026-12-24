package store

import (
	"context"
	"strings"
)

func normalizedLimit(limit, fallback, maximum int64) int64 {
	if limit <= 0 {
		return fallback
	}
	if limit > maximum {
		return maximum
	}
	return limit
}

func (p *Postgres) SearchAccounts(ctx context.Context, query string, activeSince int64, limit int64) ([]Account, error) {
	query = strings.TrimSpace(query)
	rows, err := p.db.QueryContext(ctx, `SELECT `+accountColumns+` FROM accounts WHERE ($1='' OR lower(email) LIKE '%'||lower($1)||'%' OR lower(display_name) LIKE '%'||lower($1)||'%' OR id=$1)
		AND ($3::bigint=0 OR EXISTS (SELECT 1 FROM installations i WHERE i.account_id=accounts.id AND i.status='active' AND i.revoked_at IS NULL AND i.last_seen_at >= $3::bigint))
		ORDER BY created_at DESC LIMIT $2`, query, normalizedLimit(limit, 25, 100), activeSince)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := make([]Account, 0)
	for rows.Next() {
		account, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

const internalUserColumns = `id, email, display_name, password_hash, totp_secret, totp_enabled, role, is_active, created_at, updated_at`

func scanInternalUser(row interface{ Scan(...any) error }) (InternalUser, error) {
	var user InternalUser
	err := row.Scan(&user.ID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.TotpSecret, &user.TotpEnabled, &user.Role, &user.IsActive, &user.CreatedAt, &user.UpdatedAt)
	return user, translateErr(err)
}

func (p *Postgres) CountInternalUsers(ctx context.Context) (int64, error) {
	var count int64
	err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM internal_users`).Scan(&count)
	return count, err
}

func (p *Postgres) CreateInternalUser(ctx context.Context, user InternalUser) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO internal_users (`+internalUserColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, user.ID, user.Email, user.DisplayName, user.PasswordHash, user.TotpSecret, user.TotpEnabled, user.Role, user.IsActive, user.CreatedAt, user.UpdatedAt)
	return translateErr(err)
}

func (p *Postgres) GetInternalUserByEmail(ctx context.Context, email string) (InternalUser, error) {
	return scanInternalUser(p.db.QueryRowContext(ctx, `SELECT `+internalUserColumns+` FROM internal_users WHERE lower(email)=lower($1) LIMIT 1`, email))
}

func (p *Postgres) GetInternalUserByID(ctx context.Context, id string) (InternalUser, error) {
	return scanInternalUser(p.db.QueryRowContext(ctx, `SELECT `+internalUserColumns+` FROM internal_users WHERE id=$1 LIMIT 1`, id))
}

func (p *Postgres) SetInternalTOTPSecret(ctx context.Context, userID, secret string, updatedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE internal_users SET totp_secret=$1, updated_at=$2 WHERE id=$3`, secret, updatedAt, userID)
	return err
}

func (p *Postgres) EnableInternalTOTP(ctx context.Context, userID string, updatedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE internal_users SET totp_enabled=1, updated_at=$1 WHERE id=$2`, updatedAt, userID)
	return err
}

func (p *Postgres) SetInternalUserActive(ctx context.Context, userID string, active int64, updatedAt int64) error {
	result, err := p.db.ExecContext(ctx, `UPDATE internal_users SET is_active=$1, updated_at=$2 WHERE id=$3`, active, updatedAt, userID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err == nil && affected == 0 {
		return ErrNotFound
	}
	return err
}

const internalSessionColumns = `id, internal_user_id, token_hash, mfa_verified, expires_at, created_at, last_used_at, ip, user_agent`

func scanInternalSession(row interface{ Scan(...any) error }) (InternalSession, error) {
	var session InternalSession
	err := row.Scan(&session.ID, &session.InternalUserID, &session.TokenHash, &session.MfaVerified, &session.ExpiresAt, &session.CreatedAt, &session.LastUsedAt, &session.IP, &session.UserAgent)
	return session, translateErr(err)
}

func (p *Postgres) CreateInternalSession(ctx context.Context, session InternalSession) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO internal_sessions (`+internalSessionColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, session.ID, session.InternalUserID, session.TokenHash, session.MfaVerified, session.ExpiresAt, session.CreatedAt, session.LastUsedAt, session.IP, session.UserAgent)
	return translateErr(err)
}

func (p *Postgres) GetInternalSessionByTokenHash(ctx context.Context, tokenHash string) (InternalSession, error) {
	return scanInternalSession(p.db.QueryRowContext(ctx, `SELECT `+internalSessionColumns+` FROM internal_sessions WHERE token_hash=$1 LIMIT 1`, tokenHash))
}

func (p *Postgres) TouchInternalSession(ctx context.Context, sessionID string, lastUsedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE internal_sessions SET last_used_at=$1 WHERE id=$2`, lastUsedAt, sessionID)
	return err
}

func (p *Postgres) MarkInternalSessionMFAVerified(ctx context.Context, sessionID string, lastUsedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE internal_sessions SET mfa_verified=1, last_used_at=$1 WHERE id=$2`, lastUsedAt, sessionID)
	return err
}

func (p *Postgres) DeleteInternalSession(ctx context.Context, sessionID string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM internal_sessions WHERE id=$1`, sessionID)
	return err
}

func (p *Postgres) DeleteInternalSessionsForUser(ctx context.Context, userID string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM internal_sessions WHERE internal_user_id=$1`, userID)
	return err
}

func (p *Postgres) SearchInstallations(ctx context.Context, query string, limit int64) ([]Installation, error) {
	query = strings.TrimSpace(query)
	rows, err := p.db.QueryContext(ctx, `SELECT i.id, i.account_id, i.name, i.public_url, i.server_version, i.public_key, i.fingerprint, i.credential_hash, i.activation_code_id, i.plan, i.device_limit, i.status, i.activated_at, i.last_seen_at, i.revoked_at, i.reported_device_count, i.devices_reported_at, i.created_at, i.updated_at
		FROM installations i JOIN accounts a ON a.id=i.account_id
		WHERE $1='' OR lower(i.name) LIKE '%'||lower($1)||'%' OR i.id=$1 OR i.fingerprint=$1 OR lower(COALESCE(i.public_url,'')) LIKE '%'||lower($1)||'%' OR lower(COALESCE(i.server_version,'')) LIKE '%'||lower($1)||'%' OR lower(a.email) LIKE '%'||lower($1)||'%' OR lower(a.display_name) LIKE '%'||lower($1)||'%'
		ORDER BY i.activated_at DESC LIMIT $2`, query, normalizedLimit(limit, 25, 100))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	installations := make([]Installation, 0)
	for rows.Next() {
		installation, err := scanInstallation(rows)
		if err != nil {
			return nil, err
		}
		installations = append(installations, installation)
	}
	return installations, rows.Err()
}

func (p *Postgres) ListLicenses(ctx context.Context, installationID string, limit int64) ([]License, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+licenseColumns+` FROM licenses WHERE installation_id=$1 ORDER BY license_version DESC LIMIT $2`, installationID, normalizedLimit(limit, 50, 200))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	licenses := make([]License, 0)
	for rows.Next() {
		license, err := scanLicense(rows)
		if err != nil {
			return nil, err
		}
		licenses = append(licenses, license)
	}
	return licenses, rows.Err()
}

const auditEventColumns = `id, actor_account_id, actor_internal_user_id, action, target_type, target_id, metadata_json, ip, created_at`

func scanAuditEvent(row interface{ Scan(...any) error }) (AuditEvent, error) {
	var event AuditEvent
	err := row.Scan(&event.ID, &event.ActorAccountID, &event.ActorInternalUserID, &event.Action, &event.TargetType, &event.TargetID, &event.MetadataJSON, &event.IP, &event.CreatedAt)
	return event, translateErr(err)
}

func (p *Postgres) ListAuditEvents(ctx context.Context, filter AuditEventFilter) ([]AuditEvent, error) {
	limit := normalizedLimit(filter.Limit, 100, 500)
	where := ""
	args := []any{limit}
	if filter.InstallationID != "" {
		where = `WHERE (target_type='installation' AND target_id=$2) OR (target_type='license' AND target_id IN (SELECT id FROM licenses WHERE installation_id=$2)) OR (target_type='billing_order' AND target_id IN (SELECT id FROM billing_orders WHERE installation_id=$2)) OR (target_type='billing_subscription' AND target_id IN (SELECT id FROM billing_subscriptions WHERE installation_id=$2))`
		args = append(args, filter.InstallationID)
	} else if filter.AccountID != "" {
		where = `WHERE actor_account_id=$2 OR (target_type='account' AND target_id=$2) OR (target_type='installation' AND target_id IN (SELECT id FROM installations WHERE account_id=$2)) OR (target_type='billing_order' AND target_id IN (SELECT id FROM billing_orders WHERE account_id=$2)) OR (target_type='billing_subscription' AND target_id IN (SELECT id FROM billing_subscriptions WHERE account_id=$2))`
		args = append(args, filter.AccountID)
	}
	rows, err := p.db.QueryContext(ctx, `SELECT `+auditEventColumns+` FROM audit_events `+where+` ORDER BY created_at DESC LIMIT $1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]AuditEvent, 0)
	for rows.Next() {
		event, err := scanAuditEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}
