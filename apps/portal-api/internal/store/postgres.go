package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/superard/anducore-dmc/apps/portal-api/migrations"
)

type Postgres struct {
	db *sql.DB
}

func OpenPostgres(ctx context.Context, databaseURL string) (*Postgres, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("abrir PostgreSQL: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("conectar PostgreSQL: %w", err)
	}
	store := &Postgres{db: db}
	if err := store.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (p *Postgres) migrate(ctx context.Context) error {
	if _, err := p.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at BIGINT NOT NULL)`); err != nil {
		return fmt.Errorf("criar schema_migrations do portal: %w", err)
	}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("listar migrações do portal: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		var count int
		if err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version=$1`, name).Scan(&count); err != nil {
			return fmt.Errorf("consultar migração %s: %w", name, err)
		}
		if count > 0 {
			continue
		}
		data, err := migrations.FS.ReadFile(name)
		if err != nil {
			return fmt.Errorf("ler migração %s: %w", name, err)
		}
		tx, err := p.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("iniciar migração %s: %w", name, err)
		}
		for _, statement := range splitSQL(string(data)) {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				tx.Rollback()
				return fmt.Errorf("executar migração %s: %w", name, err)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES ($1, $2)`, name, time.Now().UnixMilli()); err != nil {
			tx.Rollback()
			return fmt.Errorf("registrar migração %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("confirmar migração %s: %w", name, err)
		}
	}
	return nil
}

func splitSQL(input string) []string {
	var statements []string
	var current strings.Builder
	var quote rune
	var inLineComment bool
	runes := []rune(input)
	for i, r := range runes {
		if inLineComment {
			if r == '\n' {
				inLineComment = false
			}
			continue
		}
		switch {
		case quote == 0 && r == '-' && i+1 < len(runes) && runes[i+1] == '-':
			inLineComment = true
			continue
		case quote == 0 && (r == '\'' || r == '"'):
			quote = r
		case quote == r:
			quote = 0
		}
		if r == ';' && quote == 0 {
			if statement := strings.TrimSpace(current.String()); statement != "" {
				statements = append(statements, statement)
			}
			current.Reset()
			continue
		}
		current.WriteRune(r)
	}
	if statement := strings.TrimSpace(current.String()); statement != "" {
		statements = append(statements, statement)
	}
	return statements
}

func (p *Postgres) Close() error { return p.db.Close() }

func translateErr(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}

func (p *Postgres) CountAccounts(ctx context.Context) (int64, error) {
	var count int64
	err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts`).Scan(&count)
	return count, err
}

const accountColumns = `id, email, display_name, password_hash, totp_secret, totp_enabled, is_active, email_verified_at, preferred_language, deletion_requested_at, anonymized_at, retention_until, created_at, updated_at`

func scanAccount(row interface{ Scan(...any) error }) (Account, error) {
	var account Account
	err := row.Scan(&account.ID, &account.Email, &account.DisplayName, &account.PasswordHash, &account.TotpSecret, &account.TotpEnabled, &account.IsActive, &account.EmailVerifiedAt, &account.PreferredLanguage, &account.DeletionRequestedAt, &account.AnonymizedAt, &account.RetentionUntil, &account.CreatedAt, &account.UpdatedAt)
	return account, translateErr(err)
}

func (p *Postgres) CreateAccount(ctx context.Context, account Account) error {
	if account.PreferredLanguage == "" {
		account.PreferredLanguage = "pt-BR"
	}
	_, err := p.db.ExecContext(ctx, `INSERT INTO accounts (id, email, display_name, password_hash, totp_secret, totp_enabled, is_active, email_verified_at, preferred_language, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, account.ID, account.Email, account.DisplayName, account.PasswordHash, account.TotpSecret, account.TotpEnabled, account.IsActive, account.EmailVerifiedAt, account.PreferredLanguage, account.CreatedAt, account.UpdatedAt)
	return translateErr(err)
}

func (p *Postgres) SetAccountLanguage(ctx context.Context, accountID, language string, updatedAt int64) error {
	result, err := p.db.ExecContext(ctx, `UPDATE accounts SET preferred_language=$2, updated_at=$3 WHERE id=$1`, accountID, language, updatedAt)
	if err != nil {
		return translateErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) GetAccountByEmail(ctx context.Context, email string) (Account, error) {
	return scanAccount(p.db.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM accounts WHERE lower(email)=lower($1) LIMIT 1`, email))
}

func (p *Postgres) GetAccountByID(ctx context.Context, id string) (Account, error) {
	return scanAccount(p.db.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM accounts WHERE id=$1 LIMIT 1`, id))
}

func (p *Postgres) SetTOTPSecret(ctx context.Context, accountID, secret string, updatedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE accounts SET totp_secret=$1, updated_at=$2 WHERE id=$3`, secret, updatedAt, accountID)
	return err
}

func (p *Postgres) EnableTOTP(ctx context.Context, accountID string, updatedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE accounts SET totp_enabled=1, updated_at=$1 WHERE id=$2`, updatedAt, accountID)
	return err
}

const sessionColumns = `id, account_id, token_hash, mfa_verified, expires_at, created_at, last_used_at, ip, user_agent`

func scanSession(row interface{ Scan(...any) error }) (Session, error) {
	var session Session
	err := row.Scan(&session.ID, &session.AccountID, &session.TokenHash, &session.MfaVerified, &session.ExpiresAt, &session.CreatedAt, &session.LastUsedAt, &session.IP, &session.UserAgent)
	return session, translateErr(err)
}

func (p *Postgres) CreateSession(ctx context.Context, session Session) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO sessions (`+sessionColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, session.ID, session.AccountID, session.TokenHash, session.MfaVerified, session.ExpiresAt, session.CreatedAt, session.LastUsedAt, session.IP, session.UserAgent)
	return translateErr(err)
}

func (p *Postgres) GetSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error) {
	return scanSession(p.db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE token_hash=$1 LIMIT 1`, tokenHash))
}

func (p *Postgres) TouchSession(ctx context.Context, sessionID string, lastUsedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE sessions SET last_used_at=$1 WHERE id=$2`, lastUsedAt, sessionID)
	return err
}

func (p *Postgres) MarkSessionMFAVerified(ctx context.Context, sessionID string, lastUsedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE sessions SET mfa_verified=1, last_used_at=$1 WHERE id=$2`, lastUsedAt, sessionID)
	return err
}

func (p *Postgres) DeleteSession(ctx context.Context, sessionID string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM sessions WHERE id=$1`, sessionID)
	return err
}

const trustedBrowserColumns = `id, account_id, token_hash, expires_at, created_at, last_used_at, ip, user_agent`

func scanTrustedBrowser(row interface{ Scan(...any) error }) (TrustedBrowser, error) {
	var browser TrustedBrowser
	err := row.Scan(&browser.ID, &browser.AccountID, &browser.TokenHash, &browser.ExpiresAt, &browser.CreatedAt, &browser.LastUsedAt, &browser.IP, &browser.UserAgent)
	return browser, translateErr(err)
}

func (p *Postgres) CreateTrustedBrowser(ctx context.Context, browser TrustedBrowser) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO trusted_browsers (`+trustedBrowserColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, browser.ID, browser.AccountID, browser.TokenHash, browser.ExpiresAt, browser.CreatedAt, browser.LastUsedAt, browser.IP, browser.UserAgent)
	return translateErr(err)
}

func (p *Postgres) GetTrustedBrowserByTokenHash(ctx context.Context, tokenHash string) (TrustedBrowser, error) {
	return scanTrustedBrowser(p.db.QueryRowContext(ctx, `SELECT `+trustedBrowserColumns+` FROM trusted_browsers WHERE token_hash=$1 LIMIT 1`, tokenHash))
}

func (p *Postgres) TouchTrustedBrowser(ctx context.Context, browserID string, lastUsedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE trusted_browsers SET last_used_at=$1 WHERE id=$2`, lastUsedAt, browserID)
	return err
}

func (p *Postgres) DeleteTrustedBrowser(ctx context.Context, browserID string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM trusted_browsers WHERE id=$1`, browserID)
	return err
}

func (p *Postgres) DeleteExpiredTrustedBrowsers(ctx context.Context, now int64) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM trusted_browsers WHERE expires_at < $1`, now)
	return err
}

func (p *Postgres) DeleteTrustedBrowsersByAccount(ctx context.Context, accountID string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM trusted_browsers WHERE account_id=$1`, accountID)
	return err
}

const activationColumns = `id, account_id, code_hash, label, expires_at, max_uses, use_count, revoked_at, created_by, created_at`

func scanActivationCode(row interface{ Scan(...any) error }) (ActivationCode, error) {
	var code ActivationCode
	err := row.Scan(&code.ID, &code.AccountID, &code.CodeHash, &code.Label, &code.ExpiresAt, &code.MaxUses, &code.UseCount, &code.RevokedAt, &code.CreatedBy, &code.CreatedAt)
	return code, translateErr(err)
}

func (p *Postgres) CreateActivationCode(ctx context.Context, code ActivationCode) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO activation_codes (`+activationColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, code.ID, code.AccountID, code.CodeHash, code.Label, code.ExpiresAt, code.MaxUses, code.UseCount, code.RevokedAt, code.CreatedBy, code.CreatedAt)
	return translateErr(err)
}

func (p *Postgres) ListActivationCodes(ctx context.Context, accountID string, limit int64) ([]ActivationCode, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+activationColumns+` FROM activation_codes WHERE account_id=$1 ORDER BY created_at DESC LIMIT $2`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	codes := make([]ActivationCode, 0)
	for rows.Next() {
		code, err := scanActivationCode(rows)
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, rows.Err()
}

func (p *Postgres) GetActivationCodeByHash(ctx context.Context, codeHash string) (ActivationCode, error) {
	return scanActivationCode(p.db.QueryRowContext(ctx, `SELECT `+activationColumns+` FROM activation_codes WHERE code_hash=$1 LIMIT 1`, codeHash))
}

func (p *Postgres) ConsumeActivationCode(ctx context.Context, codeHash string, now int64) (ActivationCode, error) {
	row := p.db.QueryRowContext(ctx, `UPDATE activation_codes SET use_count=use_count+1 WHERE code_hash=$1 AND revoked_at IS NULL AND expires_at>$2 AND use_count<max_uses RETURNING `+activationColumns, codeHash, now)
	code, err := scanActivationCode(row)
	if errors.Is(err, ErrNotFound) {
		var exists int
		if lookupErr := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM activation_codes WHERE code_hash=$1`, codeHash).Scan(&exists); lookupErr == nil && exists > 0 {
			return ActivationCode{}, ErrCodeExhausted
		}
	}
	return code, err
}

func (p *Postgres) ActivateFreeInstallation(ctx context.Context, params ActivateFreeInstallationParams) (ActivationCode, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return ActivationCode{}, err
	}
	defer tx.Rollback()

	code, err := scanActivationCode(tx.QueryRowContext(ctx, `SELECT `+activationColumns+` FROM activation_codes WHERE code_hash=$1 FOR UPDATE`, params.CodeHash))
	if err != nil {
		return ActivationCode{}, err
	}
	if code.RevokedAt.Valid || code.ExpiresAt <= params.Now || code.UseCount >= code.MaxUses {
		return ActivationCode{}, ErrCodeExhausted
	}

	var lockedAccountID string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id=$1 FOR UPDATE`, code.AccountID).Scan(&lockedAccountID); err != nil {
		return ActivationCode{}, translateErr(err)
	}
	var freeInstallations int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM installations WHERE account_id=$1 AND plan='free' AND status='active'`, code.AccountID).Scan(&freeInstallations); err != nil {
		return ActivationCode{}, err
	}
	if params.Installation.Plan == "free" && freeInstallations > 0 {
		return ActivationCode{}, ErrFreeLicenseAssigned
	}
	var fingerprintConflicts int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM installations WHERE fingerprint=$1`, params.Installation.Fingerprint).Scan(&fingerprintConflicts); err != nil {
		return ActivationCode{}, err
	}
	if fingerprintConflicts > 0 {
		return ActivationCode{}, ErrConflict
	}

	result, err := tx.ExecContext(ctx, `UPDATE activation_codes SET use_count=use_count+1 WHERE id=$1 AND revoked_at IS NULL AND expires_at>$2 AND use_count<max_uses`, code.ID, params.Now)
	if err != nil {
		return ActivationCode{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return ActivationCode{}, err
	}
	if affected == 0 {
		return ActivationCode{}, ErrCodeExhausted
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO installations (`+installationColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`, params.Installation.ID, params.Installation.AccountID, params.Installation.Name, params.Installation.PublicURL, params.Installation.ServerVersion, params.Installation.PublicKey, params.Installation.Fingerprint, params.Installation.CredentialHash, params.Installation.ActivationCodeID, params.Installation.Plan, params.Installation.DeviceLimit, params.Installation.Status, params.Installation.ActivatedAt, params.Installation.LastSeenAt, params.Installation.RevokedAt, params.Installation.CreatedAt, params.Installation.UpdatedAt); err != nil {
		return ActivationCode{}, translateErr(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO licenses (`+licenseColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, params.License.ID, params.License.AccountID, params.License.InstallationID, params.License.Plan, params.License.DeviceLimit, params.License.LicenseVersion, params.License.Status, params.License.IssuedAt, params.License.ExpiresAt, params.License.CreatedAt, params.License.UpdatedAt); err != nil {
		return ActivationCode{}, translateErr(err)
	}
	if err := tx.Commit(); err != nil {
		return ActivationCode{}, err
	}
	code.UseCount++
	return code, nil
}

func (p *Postgres) ReactivateInstallation(ctx context.Context, params ReactivateInstallationParams) (ActivationCode, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return ActivationCode{}, err
	}
	defer tx.Rollback()

	code, err := scanActivationCode(tx.QueryRowContext(ctx, `SELECT `+activationColumns+` FROM activation_codes WHERE code_hash=$1 FOR UPDATE`, params.CodeHash))
	if err != nil {
		return ActivationCode{}, err
	}
	if code.RevokedAt.Valid {
		return ActivationCode{}, ErrCodeExhausted
	}

	existing, err := scanInstallation(tx.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM installations WHERE fingerprint=$1 FOR UPDATE`, params.Installation.Fingerprint))
	if errors.Is(err, ErrNotFound) {
		return ActivationCode{}, ErrConflict
	}
	if err != nil {
		return ActivationCode{}, err
	}
	if existing.ID != params.Installation.ID || existing.AccountID != code.AccountID {
		return ActivationCode{}, ErrConflict
	}
	wasRevoked := existing.Status == "revoked" || existing.RevokedAt.Valid
	if existing.Status != "active" && !wasRevoked {
		return ActivationCode{}, ErrConflict
	}

	sameActivationCode := existing.ActivationCodeID.Valid && existing.ActivationCodeID.String == code.ID
	if wasRevoked && sameActivationCode {
		return ActivationCode{}, ErrCodeExhausted
	}
	consumeCode := !sameActivationCode
	if consumeCode {
		if code.ExpiresAt <= params.Now || code.UseCount >= code.MaxUses {
			return ActivationCode{}, ErrCodeExhausted
		}
		result, err := tx.ExecContext(ctx, `UPDATE activation_codes SET use_count=use_count+1 WHERE id=$1 AND revoked_at IS NULL AND expires_at>$2 AND use_count<max_uses`, code.ID, params.Now)
		if err != nil {
			return ActivationCode{}, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return ActivationCode{}, err
		}
		if affected == 0 {
			return ActivationCode{}, ErrCodeExhausted
		}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE installations SET name=$1, public_url=$2, server_version=$3, credential_hash=$4, activation_code_id=$5, status='active', revoked_at=NULL, last_seen_at=$6, updated_at=$6 WHERE id=$7`, params.Installation.Name, params.Installation.PublicURL, params.Installation.ServerVersion, params.Installation.CredentialHash, code.ID, params.Now, params.Installation.ID); err != nil {
		return ActivationCode{}, translateErr(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO licenses (`+licenseColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, params.License.ID, params.License.AccountID, params.License.InstallationID, params.License.Plan, params.License.DeviceLimit, params.License.LicenseVersion, params.License.Status, params.License.IssuedAt, params.License.ExpiresAt, params.License.CreatedAt, params.License.UpdatedAt); err != nil {
		return ActivationCode{}, translateErr(err)
	}
	if err := tx.Commit(); err != nil {
		return ActivationCode{}, err
	}
	if consumeCode {
		code.UseCount++
	}
	return code, nil
}

const installationColumns = `id, account_id, name, public_url, server_version, public_key, fingerprint, credential_hash, activation_code_id, plan, device_limit, status, activated_at, last_seen_at, revoked_at, reported_device_count, devices_reported_at, created_at, updated_at`

func scanInstallation(row interface{ Scan(...any) error }) (Installation, error) {
	var installation Installation
	err := row.Scan(&installation.ID, &installation.AccountID, &installation.Name, &installation.PublicURL, &installation.ServerVersion, &installation.PublicKey, &installation.Fingerprint, &installation.CredentialHash, &installation.ActivationCodeID, &installation.Plan, &installation.DeviceLimit, &installation.Status, &installation.ActivatedAt, &installation.LastSeenAt, &installation.RevokedAt, &installation.ReportedDeviceCount, &installation.DevicesReportedAt, &installation.CreatedAt, &installation.UpdatedAt)
	return installation, translateErr(err)
}

func (p *Postgres) HasActiveFreeInstallation(ctx context.Context, accountID string) (bool, error) {
	var count int64
	err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM installations WHERE account_id=$1 AND plan='free' AND status='active'`, accountID).Scan(&count)
	return count > 0, err
}

func (p *Postgres) GetInstallationByFingerprint(ctx context.Context, fingerprint string) (Installation, error) {
	return scanInstallation(p.db.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM installations WHERE fingerprint=$1 LIMIT 1`, fingerprint))
}

func (p *Postgres) ListInstallations(ctx context.Context, accountID string, limit int64) ([]Installation, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+installationColumns+` FROM installations WHERE account_id=$1 ORDER BY activated_at DESC LIMIT $2`, accountID, limit)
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

func (p *Postgres) CreateInstallation(ctx context.Context, installation Installation) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO installations (`+installationColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`, installation.ID, installation.AccountID, installation.Name, installation.PublicURL, installation.ServerVersion, installation.PublicKey, installation.Fingerprint, installation.CredentialHash, installation.ActivationCodeID, installation.Plan, installation.DeviceLimit, installation.Status, installation.ActivatedAt, installation.LastSeenAt, installation.RevokedAt, installation.ReportedDeviceCount, installation.DevicesReportedAt, installation.CreatedAt, installation.UpdatedAt)
	return translateErr(err)
}

func (p *Postgres) GetInstallationByCredentialHash(ctx context.Context, credentialHash string) (Installation, error) {
	return scanInstallation(p.db.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM installations WHERE credential_hash=$1 LIMIT 1`, credentialHash))
}

func (p *Postgres) TouchInstallation(ctx context.Context, installationID string, serverVersion string, seenAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE installations SET last_seen_at=$1, updated_at=$1, server_version=COALESCE(NULLIF($2,''), server_version) WHERE id=$3`, seenAt, serverVersion, installationID)
	return err
}

func (p *Postgres) SetInstallationReportedDevices(ctx context.Context, installationID string, deviceCount int64, reportedAt int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE installations SET reported_device_count=$1, devices_reported_at=$2, updated_at=$2 WHERE id=$3`, deviceCount, reportedAt, installationID)
	return err
}

func (p *Postgres) GetInstallationByID(ctx context.Context, id string) (Installation, error) {
	return scanInstallation(p.db.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM installations WHERE id=$1 LIMIT 1`, id))
}

func (p *Postgres) RevokeInstallation(ctx context.Context, installationID, accountID string, now int64) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := revokeInstallationTx(ctx, tx, installationID, accountID, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *Postgres) MigrateInstallation(ctx context.Context, installationID, accountID string, now int64, code ActivationCode) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := revokeInstallationTx(ctx, tx, installationID, accountID, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO activation_codes (`+activationColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, code.ID, code.AccountID, code.CodeHash, code.Label, code.ExpiresAt, code.MaxUses, code.UseCount, code.RevokedAt, code.CreatedBy, code.CreatedAt); err != nil {
		return translateErr(err)
	}
	return tx.Commit()
}

func revokeInstallationTx(ctx context.Context, tx *sql.Tx, installationID, accountID string, now int64) error {
	result, err := tx.ExecContext(ctx, `UPDATE installations SET status='revoked', revoked_at=$1, updated_at=$1 WHERE id=$2 AND account_id=$3 AND status='active' AND revoked_at IS NULL`, now, installationID, accountID)
	if err != nil {
		return translateErr(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM installations WHERE id=$1 AND account_id=$2`, installationID, accountID).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			return ErrNotFound
		}
		return ErrConflict
	}
	_, err = tx.ExecContext(ctx, `UPDATE licenses SET status='revoked', updated_at=$1 WHERE installation_id=$2 AND status='active'`, now, installationID)
	return err
}

const securityTokenColumns = `id, account_id, type, token_hash, expires_at, used_at, created_ip, created_at`

func scanSecurityToken(row interface{ Scan(...any) error }) (AccountSecurityToken, error) {
	var token AccountSecurityToken
	err := row.Scan(&token.ID, &token.AccountID, &token.Type, &token.TokenHash, &token.ExpiresAt, &token.UsedAt, &token.CreatedIP, &token.CreatedAt)
	return token, translateErr(err)
}

func (p *Postgres) CreateAccountSecurityToken(ctx context.Context, token AccountSecurityToken) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO account_security_tokens (`+securityTokenColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, token.ID, token.AccountID, token.Type, token.TokenHash, token.ExpiresAt, token.UsedAt, token.CreatedIP, token.CreatedAt)
	return translateErr(err)
}

func (p *Postgres) ConsumeEmailVerificationToken(ctx context.Context, tokenHash string, now int64) (AccountSecurityToken, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return AccountSecurityToken{}, err
	}
	defer tx.Rollback()
	token, err := scanSecurityToken(tx.QueryRowContext(ctx, `SELECT `+securityTokenColumns+` FROM account_security_tokens WHERE type='email_verification' AND token_hash=$1 FOR UPDATE`, tokenHash))
	if err != nil {
		return AccountSecurityToken{}, err
	}
	if token.UsedAt.Valid || token.ExpiresAt <= now {
		return AccountSecurityToken{}, ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `UPDATE account_security_tokens SET used_at=$1 WHERE id=$2`, now, token.ID); err != nil {
		return AccountSecurityToken{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET email_verified_at=$1, updated_at=$1 WHERE id=$2`, now, token.AccountID); err != nil {
		return AccountSecurityToken{}, err
	}
	if err := tx.Commit(); err != nil {
		return AccountSecurityToken{}, err
	}
	token.UsedAt = sql.NullInt64{Int64: now, Valid: true}
	return token, nil
}

func (p *Postgres) ConsumePasswordResetToken(ctx context.Context, tokenHash, passwordHash string, now int64) (AccountSecurityToken, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return AccountSecurityToken{}, err
	}
	defer tx.Rollback()
	token, err := scanSecurityToken(tx.QueryRowContext(ctx, `SELECT `+securityTokenColumns+` FROM account_security_tokens WHERE type='password_reset' AND token_hash=$1 FOR UPDATE`, tokenHash))
	if err != nil {
		return AccountSecurityToken{}, err
	}
	if token.UsedAt.Valid || token.ExpiresAt <= now {
		return AccountSecurityToken{}, ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `UPDATE account_security_tokens SET used_at=$1 WHERE account_id=$2 AND type='password_reset' AND used_at IS NULL`, now, token.AccountID); err != nil {
		return AccountSecurityToken{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET password_hash=$1, updated_at=$2 WHERE id=$3`, passwordHash, now, token.AccountID); err != nil {
		return AccountSecurityToken{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id=$1`, token.AccountID); err != nil {
		return AccountSecurityToken{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM trusted_browsers WHERE account_id=$1`, token.AccountID); err != nil {
		return AccountSecurityToken{}, err
	}
	if err := tx.Commit(); err != nil {
		return AccountSecurityToken{}, err
	}
	token.UsedAt = sql.NullInt64{Int64: now, Valid: true}
	return token, nil
}

func (p *Postgres) InvalidateAccountSecurityTokens(ctx context.Context, accountID, tokenType string, now int64) error {
	_, err := p.db.ExecContext(ctx, `UPDATE account_security_tokens SET used_at=$1 WHERE account_id=$2 AND type=$3 AND used_at IS NULL`, now, accountID, tokenType)
	return err
}

const licenseColumns = `id, account_id, installation_id, plan, device_limit, license_version, status, issued_at, expires_at, created_at, updated_at`

func scanLicense(row interface{ Scan(...any) error }) (License, error) {
	var license License
	err := row.Scan(&license.ID, &license.AccountID, &license.InstallationID, &license.Plan, &license.DeviceLimit, &license.LicenseVersion, &license.Status, &license.IssuedAt, &license.ExpiresAt, &license.CreatedAt, &license.UpdatedAt)
	return license, translateErr(err)
}

func (p *Postgres) CreateLicense(ctx context.Context, license License) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO licenses (`+licenseColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, license.ID, license.AccountID, license.InstallationID, license.Plan, license.DeviceLimit, license.LicenseVersion, license.Status, license.IssuedAt, license.ExpiresAt, license.CreatedAt, license.UpdatedAt)
	return translateErr(err)
}

func (p *Postgres) GetLatestLicense(ctx context.Context, installationID string) (License, error) {
	return scanLicense(p.db.QueryRowContext(ctx, `SELECT `+licenseColumns+` FROM licenses WHERE installation_id=$1 ORDER BY license_version DESC LIMIT 1`, installationID))
}

func (p *Postgres) CreateAuditEvent(ctx context.Context, event AuditEvent) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO audit_events (id, actor_account_id, actor_internal_user_id, action, target_type, target_id, metadata_json, ip, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, event.ID, event.ActorAccountID, event.ActorInternalUserID, event.Action, event.TargetType, event.TargetID, event.MetadataJSON, event.IP, event.CreatedAt)
	return err
}
