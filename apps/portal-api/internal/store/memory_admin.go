package store

import (
	"context"
	"sort"
	"strings"
)

func memoryLimit(limit, fallback, maximum int64) int64 {
	if limit <= 0 {
		return fallback
	}
	if limit > maximum {
		return maximum
	}
	return limit
}

func matchesAdminQuery(query string, values ...string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), query) {
			return true
		}
	}
	return false
}

func (m *Memory) SearchAccounts(_ context.Context, query string, activeSince int64, limit int64) ([]Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	accounts := make([]Account, 0)
	for _, account := range m.accounts {
		if !matchesAdminQuery(query, account.ID, account.Email, account.DisplayName) {
			continue
		}
		if activeSince > 0 && !m.hasRecentActiveInstallation(account.ID, activeSince) {
			continue
		}
		accounts = append(accounts, account)
	}
	sort.Slice(accounts, func(i, j int) bool { return accounts[i].CreatedAt > accounts[j].CreatedAt })
	if limit = memoryLimit(limit, 25, 100); int64(len(accounts)) > limit {
		accounts = accounts[:limit]
	}
	return accounts, nil
}

func (m *Memory) hasRecentActiveInstallation(accountID string, activeSince int64) bool {
	for _, installation := range m.installations {
		if installation.AccountID == accountID && installation.Status == "active" && !installation.RevokedAt.Valid && installation.LastSeenAt >= activeSince {
			return true
		}
	}
	return false
}

func (m *Memory) CountInternalUsers(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return int64(len(m.internalUsers)), nil
}

func (m *Memory) CreateInternalUser(_ context.Context, user InternalUser) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.internalUsers {
		if strings.EqualFold(existing.Email, user.Email) {
			return ErrConflict
		}
	}
	m.internalUsers[user.ID] = user
	return nil
}

func (m *Memory) GetInternalUserByEmail(_ context.Context, email string) (InternalUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, user := range m.internalUsers {
		if strings.EqualFold(user.Email, email) {
			return user, nil
		}
	}
	return InternalUser{}, ErrNotFound
}

func (m *Memory) GetInternalUserByID(_ context.Context, id string) (InternalUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.internalUsers[id]
	if !ok {
		return InternalUser{}, ErrNotFound
	}
	return user, nil
}

func (m *Memory) SetInternalTOTPSecret(_ context.Context, userID, secret string, updatedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.internalUsers[userID]
	if !ok {
		return ErrNotFound
	}
	user.TotpSecret = stringNull(secret)
	user.UpdatedAt = updatedAt
	m.internalUsers[userID] = user
	return nil
}

func (m *Memory) EnableInternalTOTP(_ context.Context, userID string, updatedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.internalUsers[userID]
	if !ok {
		return ErrNotFound
	}
	user.TotpEnabled = 1
	user.UpdatedAt = updatedAt
	m.internalUsers[userID] = user
	return nil
}

func (m *Memory) SetInternalUserActive(_ context.Context, userID string, active int64, updatedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.internalUsers[userID]
	if !ok {
		return ErrNotFound
	}
	user.IsActive = active
	user.UpdatedAt = updatedAt
	m.internalUsers[userID] = user
	return nil
}

func (m *Memory) CreateInternalSession(_ context.Context, session InternalSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.internalSessions[session.ID] = session
	return nil
}

func (m *Memory) GetInternalSessionByTokenHash(_ context.Context, tokenHash string) (InternalSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, session := range m.internalSessions {
		if session.TokenHash == tokenHash {
			return session, nil
		}
	}
	return InternalSession{}, ErrNotFound
}

func (m *Memory) TouchInternalSession(_ context.Context, sessionID string, lastUsedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.internalSessions[sessionID]
	if !ok {
		return ErrNotFound
	}
	session.LastUsedAt = lastUsedAt
	m.internalSessions[sessionID] = session
	return nil
}

func (m *Memory) MarkInternalSessionMFAVerified(_ context.Context, sessionID string, lastUsedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.internalSessions[sessionID]
	if !ok {
		return ErrNotFound
	}
	session.MfaVerified = 1
	session.LastUsedAt = lastUsedAt
	m.internalSessions[sessionID] = session
	return nil
}

func (m *Memory) DeleteInternalSession(_ context.Context, sessionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.internalSessions, sessionID)
	return nil
}

func (m *Memory) DeleteInternalSessionsForUser(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, session := range m.internalSessions {
		if session.InternalUserID == userID {
			delete(m.internalSessions, id)
		}
	}
	return nil
}

func (m *Memory) SearchInstallations(_ context.Context, query string, limit int64) ([]Installation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	installations := make([]Installation, 0)
	for _, installation := range m.installations {
		account := m.accounts[installation.AccountID]
		values := []string{installation.ID, installation.Name, installation.Fingerprint, installation.Status, account.Email, account.DisplayName}
		if installation.PublicURL.Valid {
			values = append(values, installation.PublicURL.String)
		}
		if installation.ServerVersion.Valid {
			values = append(values, installation.ServerVersion.String)
		}
		if matchesAdminQuery(query, values...) {
			installations = append(installations, installation)
		}
	}
	sort.Slice(installations, func(i, j int) bool { return installations[i].ActivatedAt > installations[j].ActivatedAt })
	if limit = memoryLimit(limit, 25, 100); int64(len(installations)) > limit {
		installations = installations[:limit]
	}
	return installations, nil
}

func (m *Memory) ListLicenses(_ context.Context, installationID string, limit int64) ([]License, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	licenses := make([]License, 0)
	for _, license := range m.licenses {
		if license.InstallationID == installationID {
			licenses = append(licenses, license)
		}
	}
	sort.Slice(licenses, func(i, j int) bool { return licenses[i].LicenseVersion > licenses[j].LicenseVersion })
	if limit = memoryLimit(limit, 50, 200); int64(len(licenses)) > limit {
		licenses = licenses[:limit]
	}
	return licenses, nil
}

func installationIDsForAccount(installations map[string]Installation, accountID string) map[string]bool {
	ids := map[string]bool{}
	for _, installation := range installations {
		if installation.AccountID == accountID {
			ids[installation.ID] = true
		}
	}
	return ids
}

func (m *Memory) ListAuditEvents(_ context.Context, filter AuditEventFilter) ([]AuditEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	events := make([]AuditEvent, 0)
	installationIDs := map[string]bool{}
	if filter.AccountID != "" {
		installationIDs = installationIDsForAccount(m.installations, filter.AccountID)
	}
	for _, event := range m.auditEvents {
		include := filter.AccountID == "" && filter.InstallationID == ""
		if filter.AccountID != "" {
			include = event.ActorAccountID.Valid && event.ActorAccountID.String == filter.AccountID
			include = include || (event.TargetType.Valid && event.TargetType.String == "account" && event.TargetID.Valid && event.TargetID.String == filter.AccountID)
			include = include || (event.TargetType.Valid && event.TargetType.String == "installation" && event.TargetID.Valid && installationIDs[event.TargetID.String])
		}
		if filter.InstallationID != "" {
			include = event.TargetID.Valid && event.TargetID.String == filter.InstallationID
		}
		if include {
			events = append(events, event)
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].CreatedAt > events[j].CreatedAt })
	limit := memoryLimit(filter.Limit, 100, 500)
	if int64(len(events)) > limit {
		events = events[:limit]
	}
	return events, nil
}
