package store

import (
	"context"
	"sort"
	"strings"
	"sync"
)

// Memory é uma implementação de teste/desenvolvimento unitário. A persistência
// operacional do portal é PostgreSQL.
type Memory struct {
	mu sync.Mutex

	accounts      map[string]Account
	sessions      map[string]Session
	activation    map[string]ActivationCode
	installations map[string]Installation
	licenses      map[string]License
	auditEvents   map[string]AuditEvent
}

func NewMemory() *Memory {
	return &Memory{
		accounts:      map[string]Account{},
		sessions:      map[string]Session{},
		activation:    map[string]ActivationCode{},
		installations: map[string]Installation{},
		licenses:      map[string]License{},
		auditEvents:   map[string]AuditEvent{},
	}
}

func (m *Memory) Close() error { return nil }

func (m *Memory) CountAccounts(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return int64(len(m.accounts)), nil
}

func (m *Memory) CreateAccount(_ context.Context, account Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.accounts {
		if strings.EqualFold(existing.Email, account.Email) {
			return ErrConflict
		}
	}
	m.accounts[account.ID] = account
	return nil
}

func (m *Memory) GetAccountByEmail(_ context.Context, email string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, account := range m.accounts {
		if strings.EqualFold(account.Email, email) {
			return account, nil
		}
	}
	return Account{}, ErrNotFound
}

func (m *Memory) GetAccountByID(_ context.Context, id string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	account, ok := m.accounts[id]
	if !ok {
		return Account{}, ErrNotFound
	}
	return account, nil
}

func (m *Memory) SetTOTPSecret(_ context.Context, accountID, secret string, updatedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	account, ok := m.accounts[accountID]
	if !ok {
		return ErrNotFound
	}
	account.TotpSecret = stringNull(secret)
	account.UpdatedAt = updatedAt
	m.accounts[accountID] = account
	return nil
}

func (m *Memory) EnableTOTP(_ context.Context, accountID string, updatedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	account, ok := m.accounts[accountID]
	if !ok {
		return ErrNotFound
	}
	account.TotpEnabled = 1
	account.UpdatedAt = updatedAt
	m.accounts[accountID] = account
	return nil
}

func (m *Memory) CreateSession(_ context.Context, session Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[session.ID] = session
	return nil
}

func (m *Memory) GetSessionByTokenHash(_ context.Context, tokenHash string) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, session := range m.sessions {
		if session.TokenHash == tokenHash {
			return session, nil
		}
	}
	return Session{}, ErrNotFound
}

func (m *Memory) TouchSession(_ context.Context, sessionID string, lastUsedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[sessionID]
	if !ok {
		return ErrNotFound
	}
	session.LastUsedAt = lastUsedAt
	m.sessions[sessionID] = session
	return nil
}

func (m *Memory) MarkSessionMFAVerified(_ context.Context, sessionID string, lastUsedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[sessionID]
	if !ok {
		return ErrNotFound
	}
	session.MfaVerified = 1
	session.LastUsedAt = lastUsedAt
	m.sessions[sessionID] = session
	return nil
}

func (m *Memory) DeleteSession(_ context.Context, sessionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, sessionID)
	return nil
}

func (m *Memory) CreateActivationCode(_ context.Context, code ActivationCode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.activation {
		if existing.CodeHash == code.CodeHash {
			return ErrConflict
		}
	}
	m.activation[code.ID] = code
	return nil
}

func (m *Memory) ListActivationCodes(_ context.Context, accountID string, limit int64) ([]ActivationCode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	codes := make([]ActivationCode, 0)
	for _, code := range m.activation {
		if code.AccountID == accountID {
			codes = append(codes, code)
		}
	}
	sort.Slice(codes, func(i, j int) bool { return codes[i].CreatedAt > codes[j].CreatedAt })
	if limit > 0 && int64(len(codes)) > limit {
		codes = codes[:limit]
	}
	return codes, nil
}

func (m *Memory) GetActivationCodeByHash(_ context.Context, codeHash string) (ActivationCode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, code := range m.activation {
		if code.CodeHash == codeHash {
			return code, nil
		}
	}
	return ActivationCode{}, ErrNotFound
}

func (m *Memory) ConsumeActivationCode(_ context.Context, codeHash string, now int64) (ActivationCode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, code := range m.activation {
		if code.CodeHash != codeHash {
			continue
		}
		if code.RevokedAt.Valid || code.ExpiresAt <= now || code.UseCount >= code.MaxUses {
			return ActivationCode{}, ErrCodeExhausted
		}
		code.UseCount++
		m.activation[id] = code
		return code, nil
	}
	return ActivationCode{}, ErrNotFound
}

func (m *Memory) ActivateFreeInstallation(_ context.Context, params ActivateFreeInstallationParams) (ActivationCode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var code ActivationCode
	found := false
	for _, candidate := range m.activation {
		if candidate.CodeHash == params.CodeHash {
			code = candidate
			found = true
			break
		}
	}
	if !found {
		return ActivationCode{}, ErrNotFound
	}
	if code.RevokedAt.Valid || code.ExpiresAt <= params.Now || code.UseCount >= code.MaxUses {
		return ActivationCode{}, ErrCodeExhausted
	}
	for _, existing := range m.installations {
		if existing.Fingerprint == params.Installation.Fingerprint || existing.ID == params.Installation.ID {
			return ActivationCode{}, ErrConflict
		}
		if existing.AccountID == code.AccountID && existing.Plan == "free" && existing.Status == "active" {
			return ActivationCode{}, ErrFreeLicenseAssigned
		}
	}
	if _, exists := m.licenses[params.License.ID]; exists {
		return ActivationCode{}, ErrConflict
	}
	code.UseCount++
	m.activation[code.ID] = code
	m.installations[params.Installation.ID] = params.Installation
	m.licenses[params.License.ID] = params.License
	return code, nil
}

func (m *Memory) ReactivateInstallation(_ context.Context, params ReactivateInstallationParams) (ActivationCode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var code ActivationCode
	found := false
	for _, candidate := range m.activation {
		if candidate.CodeHash == params.CodeHash {
			code = candidate
			found = true
			break
		}
	}
	if !found {
		return ActivationCode{}, ErrNotFound
	}
	if code.RevokedAt.Valid {
		return ActivationCode{}, ErrCodeExhausted
	}

	var existing Installation
	found = false
	for _, candidate := range m.installations {
		if candidate.Fingerprint == params.Installation.Fingerprint {
			existing = candidate
			found = true
			break
		}
	}
	if !found {
		return ActivationCode{}, ErrConflict
	}
	if existing.ID != params.Installation.ID || existing.AccountID != code.AccountID || existing.Status != "active" || existing.RevokedAt.Valid {
		return ActivationCode{}, ErrConflict
	}

	for _, existingLicense := range m.licenses {
		if existingLicense.InstallationID == params.License.InstallationID && existingLicense.LicenseVersion == params.License.LicenseVersion {
			return ActivationCode{}, ErrConflict
		}
	}

	sameActivationCode := existing.ActivationCodeID.Valid && existing.ActivationCodeID.String == code.ID
	consumeCode := !sameActivationCode
	if consumeCode {
		if code.ExpiresAt <= params.Now || code.UseCount >= code.MaxUses {
			return ActivationCode{}, ErrCodeExhausted
		}
		code.UseCount++
		m.activation[code.ID] = code
	}
	updated := params.Installation
	updated.ActivationCodeID = stringNull(code.ID)
	m.installations[updated.ID] = updated
	m.licenses[params.License.ID] = params.License
	return code, nil
}

func (m *Memory) HasActiveFreeInstallation(_ context.Context, accountID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, installation := range m.installations {
		if installation.AccountID == accountID && installation.Plan == "free" && installation.Status == "active" {
			return true, nil
		}
	}
	return false, nil
}

func (m *Memory) GetInstallationByFingerprint(_ context.Context, fingerprint string) (Installation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, installation := range m.installations {
		if installation.Fingerprint == fingerprint {
			return installation, nil
		}
	}
	return Installation{}, ErrNotFound
}

func (m *Memory) ListInstallations(_ context.Context, accountID string, limit int64) ([]Installation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	installations := make([]Installation, 0)
	for _, installation := range m.installations {
		if installation.AccountID == accountID {
			installations = append(installations, installation)
		}
	}
	sort.Slice(installations, func(i, j int) bool { return installations[i].ActivatedAt > installations[j].ActivatedAt })
	if limit > 0 && int64(len(installations)) > limit {
		installations = installations[:limit]
	}
	return installations, nil
}

func (m *Memory) CreateInstallation(_ context.Context, installation Installation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.installations {
		if existing.Fingerprint == installation.Fingerprint {
			return ErrConflict
		}
	}
	m.installations[installation.ID] = installation
	return nil
}

func (m *Memory) GetInstallationByCredentialHash(_ context.Context, credentialHash string) (Installation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, installation := range m.installations {
		if installation.CredentialHash == credentialHash {
			return installation, nil
		}
	}
	return Installation{}, ErrNotFound
}

func (m *Memory) TouchInstallation(_ context.Context, installationID string, serverVersion string, seenAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	installation, ok := m.installations[installationID]
	if !ok {
		return ErrNotFound
	}
	installation.LastSeenAt = seenAt
	installation.UpdatedAt = seenAt
	if serverVersion != "" {
		installation.ServerVersion = stringNull(serverVersion)
	}
	m.installations[installationID] = installation
	return nil
}

func (m *Memory) CreateLicense(_ context.Context, license License) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.licenses {
		if existing.InstallationID == license.InstallationID && existing.LicenseVersion == license.LicenseVersion {
			return ErrConflict
		}
	}
	m.licenses[license.ID] = license
	return nil
}

func (m *Memory) GetLatestLicense(_ context.Context, installationID string) (License, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var latest License
	found := false
	for _, license := range m.licenses {
		if license.InstallationID == installationID && (!found || license.LicenseVersion > latest.LicenseVersion) {
			latest = license
			found = true
		}
	}
	if !found {
		return License{}, ErrNotFound
	}
	return latest, nil
}

func (m *Memory) CreateAuditEvent(_ context.Context, event AuditEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.auditEvents[event.ID] = event
	return nil
}
