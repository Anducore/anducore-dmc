package store

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"sync"
)

// Memory é uma implementação de teste/desenvolvimento unitário. A persistência
// operacional do portal é PostgreSQL.
type Memory struct {
	mu sync.Mutex

	accounts             map[string]Account
	sessions             map[string]Session
	trustedBrowsers      map[string]TrustedBrowser
	internalUsers        map[string]InternalUser
	internalSessions     map[string]InternalSession
	activation           map[string]ActivationCode
	installations        map[string]Installation
	licenses             map[string]License
	auditEvents          map[string]AuditEvent
	securityTokens       map[string]AccountSecurityToken
	billingOrders        map[string]BillingOrder
	billingSubscriptions map[string]BillingSubscription
	billingEvents        map[string]BillingWebhookEvent
	promoKeys            map[string]PromoKey
	promoRedemptions     map[string]PromoRedemption
	supportNotes         map[string]SupportNote
	supportTickets       map[string]SupportTicket
	supportMessages      map[string]SupportTicketMessage
	supportAttachments   map[string]SupportAttachment
	ticketSeq            int64
}

func NewMemory() *Memory {
	return &Memory{
		accounts:             map[string]Account{},
		sessions:             map[string]Session{},
		trustedBrowsers:      map[string]TrustedBrowser{},
		internalUsers:        map[string]InternalUser{},
		internalSessions:     map[string]InternalSession{},
		activation:           map[string]ActivationCode{},
		installations:        map[string]Installation{},
		licenses:             map[string]License{},
		auditEvents:          map[string]AuditEvent{},
		securityTokens:       map[string]AccountSecurityToken{},
		billingOrders:        map[string]BillingOrder{},
		billingSubscriptions: map[string]BillingSubscription{},
		billingEvents:        map[string]BillingWebhookEvent{},
		promoKeys:            map[string]PromoKey{},
		promoRedemptions:     map[string]PromoRedemption{},
		supportNotes:         map[string]SupportNote{},
		supportTickets:       map[string]SupportTicket{},
		supportMessages:      map[string]SupportTicketMessage{},
		supportAttachments:   map[string]SupportAttachment{},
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

func (m *Memory) SetAccountLanguage(_ context.Context, accountID, language string, updatedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	account, ok := m.accounts[accountID]
	if !ok {
		return ErrNotFound
	}
	account.PreferredLanguage = language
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

func (m *Memory) CreateTrustedBrowser(_ context.Context, browser TrustedBrowser) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.trustedBrowsers[browser.ID] = browser
	return nil
}

func (m *Memory) GetTrustedBrowserByTokenHash(_ context.Context, tokenHash string) (TrustedBrowser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, browser := range m.trustedBrowsers {
		if browser.TokenHash == tokenHash {
			return browser, nil
		}
	}
	return TrustedBrowser{}, ErrNotFound
}

func (m *Memory) TouchTrustedBrowser(_ context.Context, browserID string, lastUsedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	browser, ok := m.trustedBrowsers[browserID]
	if !ok {
		return ErrNotFound
	}
	browser.LastUsedAt = lastUsedAt
	m.trustedBrowsers[browserID] = browser
	return nil
}

func (m *Memory) DeleteTrustedBrowser(_ context.Context, browserID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.trustedBrowsers, browserID)
	return nil
}

func (m *Memory) DeleteExpiredTrustedBrowsers(_ context.Context, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, browser := range m.trustedBrowsers {
		if browser.ExpiresAt < now {
			delete(m.trustedBrowsers, id)
		}
	}
	return nil
}

func (m *Memory) DeleteTrustedBrowsersByAccount(_ context.Context, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, browser := range m.trustedBrowsers {
		if browser.AccountID == accountID {
			delete(m.trustedBrowsers, id)
		}
	}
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
		if params.Installation.Plan == "free" && existing.AccountID == code.AccountID && existing.Plan == "free" && existing.Status == "active" {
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
	if existing.ID != params.Installation.ID || existing.AccountID != code.AccountID {
		return ActivationCode{}, ErrConflict
	}
	wasRevoked := existing.Status == "revoked" || existing.RevokedAt.Valid
	if existing.Status != "active" && !wasRevoked {
		return ActivationCode{}, ErrConflict
	}

	for _, existingLicense := range m.licenses {
		if existingLicense.InstallationID == params.License.InstallationID && existingLicense.LicenseVersion == params.License.LicenseVersion {
			return ActivationCode{}, ErrConflict
		}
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
		code.UseCount++
		m.activation[code.ID] = code
	}
	updated := params.Installation
	updated.Status = "active"
	updated.RevokedAt.Valid = false
	updated.RevokedAt.Int64 = 0
	updated.ActivationCodeID = stringNull(code.ID)
	m.installations[updated.ID] = updated
	m.licenses[params.License.ID] = params.License
	return code, nil
}

func (m *Memory) CreatePromoKey(_ context.Context, key PromoKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.promoKeys[key.ID]; exists {
		return ErrConflict
	}
	for _, existing := range m.promoKeys {
		if existing.CodeHash == key.CodeHash {
			return ErrConflict
		}
	}
	m.promoKeys[key.ID] = key
	return nil
}

func (m *Memory) GetPromoKeyByHash(_ context.Context, codeHash string) (PromoKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, key := range m.promoKeys {
		if key.CodeHash == codeHash {
			return key, nil
		}
	}
	return PromoKey{}, ErrNotFound
}

func (m *Memory) GetPromoKeyByID(_ context.Context, id string) (PromoKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, ok := m.promoKeys[id]
	if !ok {
		return PromoKey{}, ErrNotFound
	}
	return key, nil
}

func (m *Memory) ListPromoKeys(_ context.Context, limit int64) ([]PromoKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := make([]PromoKey, 0, len(m.promoKeys))
	for _, key := range m.promoKeys {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].CreatedAt > keys[j].CreatedAt })
	if limit > 0 && int64(len(keys)) > limit {
		keys = keys[:limit]
	}
	return keys, nil
}

func (m *Memory) RevokePromoKey(_ context.Context, id string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, ok := m.promoKeys[id]
	if !ok {
		return ErrNotFound
	}
	if key.RevokedAt.Valid || key.UseCount >= key.MaxUses {
		return ErrConflict
	}
	key.RevokedAt = sql.NullInt64{Int64: now, Valid: true}
	m.promoKeys[id] = key
	return nil
}

func (m *Memory) RedeemPromoKey(_ context.Context, params RedeemPromoKeyParams) (PromoKey, PromoRedemption, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var key PromoKey
	found := false
	for _, candidate := range m.promoKeys {
		if candidate.CodeHash == params.CodeHash {
			key = candidate
			found = true
			break
		}
	}
	if !found {
		return PromoKey{}, PromoRedemption{}, ErrNotFound
	}
	if key.RevokedAt.Valid || key.RedeemBy <= params.Now || key.UseCount >= key.MaxUses {
		return PromoKey{}, PromoRedemption{}, ErrCodeExhausted
	}
	installation, ok := m.installations[params.InstallationID]
	if !ok || installation.AccountID != params.AccountID || installation.Status != "active" || installation.RevokedAt.Valid {
		return PromoKey{}, PromoRedemption{}, ErrConflict
	}
	if _, exists := m.promoRedemptions[params.RedemptionID]; exists {
		return PromoKey{}, PromoRedemption{}, ErrConflict
	}
	redemption := PromoRedemption{
		ID:             params.RedemptionID,
		KeyID:          key.ID,
		AccountID:      params.AccountID,
		InstallationID: params.InstallationID,
		ProductCode:    key.ProductCode,
		Capacity:       params.Capacity,
		RedeemedAt:     params.Now,
		ExpiresAt:      params.ExpiresAt,
	}
	key.UseCount++
	m.promoKeys[key.ID] = key
	m.promoRedemptions[redemption.ID] = redemption
	return key, redemption, nil
}

func (m *Memory) ListAccountPromoRedemptions(_ context.Context, accountID string, limit int64) ([]PromoRedemption, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]PromoRedemption, 0)
	for _, redemption := range m.promoRedemptions {
		if redemption.AccountID == accountID {
			items = append(items, redemption)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].RedeemedAt > items[j].RedeemedAt })
	if limit > 0 && int64(len(items)) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (m *Memory) ListInstallationPromoGrants(_ context.Context, installationID string, now int64) ([]PromoRedemption, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]PromoRedemption, 0)
	for _, redemption := range m.promoRedemptions {
		if redemption.InstallationID == installationID && !redemption.RevokedAt.Valid && redemption.ExpiresAt > now {
			items = append(items, redemption)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].RedeemedAt > items[j].RedeemedAt })
	return items, nil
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

func (m *Memory) SetInstallationReportedDevices(_ context.Context, installationID string, deviceCount int64, reportedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	installation, ok := m.installations[installationID]
	if !ok {
		return ErrNotFound
	}
	installation.ReportedDeviceCount = sql.NullInt64{Int64: deviceCount, Valid: true}
	installation.DevicesReportedAt = sql.NullInt64{Int64: reportedAt, Valid: true}
	installation.UpdatedAt = reportedAt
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

func (m *Memory) CreateBillingOrder(_ context.Context, order BillingOrder) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.billingOrders[order.ID]; exists {
		return ErrConflict
	}
	m.billingOrders[order.ID] = order
	return nil
}

func (m *Memory) SaveBillingOrder(_ context.Context, order BillingOrder) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.billingOrders[order.ID]; !exists {
		return ErrNotFound
	}
	m.billingOrders[order.ID] = order
	return nil
}

func (m *Memory) GetBillingOrderByID(_ context.Context, id string) (BillingOrder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	order, ok := m.billingOrders[id]
	if !ok {
		return BillingOrder{}, ErrNotFound
	}
	return order, nil
}

func (m *Memory) GetBillingOrderByTransactionID(_ context.Context, transactionID string) (BillingOrder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, order := range m.billingOrders {
		if order.ProviderTransactionID.Valid && order.ProviderTransactionID.String == transactionID {
			return order, nil
		}
	}
	return BillingOrder{}, ErrNotFound
}

func (m *Memory) ListBillingOrders(_ context.Context, accountID string, limit int64) ([]BillingOrder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	orders := make([]BillingOrder, 0)
	for _, order := range m.billingOrders {
		if order.AccountID == accountID {
			orders = append(orders, order)
		}
	}
	sort.Slice(orders, func(i, j int) bool { return orders[i].CreatedAt > orders[j].CreatedAt })
	if limit > 0 && int64(len(orders)) > limit {
		orders = orders[:limit]
	}
	return orders, nil
}

func (m *Memory) UpsertBillingSubscription(_ context.Context, subscription BillingSubscription) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, existing := range m.billingSubscriptions {
		if existing.ProviderSubscriptionID == subscription.ProviderSubscriptionID && id != subscription.ID {
			if subscription.LastEventAt < existing.LastEventAt {
				return nil
			}
			subscription.ID = id
			break
		}
	}
	if existing, ok := m.billingSubscriptions[subscription.ID]; ok && subscription.LastEventAt < existing.LastEventAt {
		return nil
	}
	m.billingSubscriptions[subscription.ID] = subscription
	return nil
}

func (m *Memory) GetBillingSubscriptionByID(_ context.Context, id string) (BillingSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	subscription, ok := m.billingSubscriptions[id]
	if !ok {
		return BillingSubscription{}, ErrNotFound
	}
	return subscription, nil
}

func (m *Memory) GetBillingSubscriptionByProviderID(_ context.Context, providerSubscriptionID string) (BillingSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, subscription := range m.billingSubscriptions {
		if subscription.ProviderSubscriptionID == providerSubscriptionID {
			return subscription, nil
		}
	}
	return BillingSubscription{}, ErrNotFound
}

func (m *Memory) ListBillingSubscriptions(_ context.Context, accountID string, limit int64) ([]BillingSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	subscriptions := make([]BillingSubscription, 0)
	for _, subscription := range m.billingSubscriptions {
		if subscription.AccountID == accountID {
			subscriptions = append(subscriptions, subscription)
		}
	}
	sort.Slice(subscriptions, func(i, j int) bool { return subscriptions[i].CreatedAt > subscriptions[j].CreatedAt })
	if limit > 0 && int64(len(subscriptions)) > limit {
		subscriptions = subscriptions[:limit]
	}
	return subscriptions, nil
}

func (m *Memory) ListInstallationBillingSubscriptions(_ context.Context, installationID string) ([]BillingSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	subscriptions := make([]BillingSubscription, 0)
	for _, subscription := range m.billingSubscriptions {
		if subscription.InstallationID == installationID {
			subscriptions = append(subscriptions, subscription)
		}
	}
	sort.Slice(subscriptions, func(i, j int) bool { return subscriptions[i].CreatedAt > subscriptions[j].CreatedAt })
	return subscriptions, nil
}

func (m *Memory) CreateBillingWebhookEvent(_ context.Context, event BillingWebhookEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.billingEvents[event.EventID]; exists {
		return ErrConflict
	}
	m.billingEvents[event.EventID] = event
	return nil
}

func (m *Memory) GetBillingWebhookEvent(_ context.Context, eventID string) (BillingWebhookEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	event, ok := m.billingEvents[eventID]
	if !ok {
		return BillingWebhookEvent{}, ErrNotFound
	}
	return event, nil
}

func (m *Memory) MarkBillingWebhookEventProcessed(_ context.Context, eventID string, processingError string, processedAt int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	event, ok := m.billingEvents[eventID]
	if !ok {
		return ErrNotFound
	}
	event.ProcessedAt = sql.NullInt64{Int64: processedAt, Valid: true}
	if processingError != "" {
		event.ProcessingError = stringNull(processingError)
	}
	m.billingEvents[eventID] = event
	return nil
}

func (m *Memory) CreateAuditEvent(_ context.Context, event AuditEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.auditEvents[event.ID] = event
	return nil
}

func (m *Memory) CreateAccountSecurityToken(_ context.Context, token AccountSecurityToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.securityTokens {
		if existing.Type == token.Type && existing.TokenHash == token.TokenHash {
			return ErrConflict
		}
	}
	m.securityTokens[token.ID] = token
	return nil
}

func (m *Memory) ConsumeEmailVerificationToken(_ context.Context, tokenHash string, now int64) (AccountSecurityToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, token := range m.securityTokens {
		if token.Type != "email_verification" || token.TokenHash != tokenHash {
			continue
		}
		if token.UsedAt.Valid || token.ExpiresAt <= now {
			return AccountSecurityToken{}, ErrNotFound
		}
		account, ok := m.accounts[token.AccountID]
		if !ok {
			return AccountSecurityToken{}, ErrNotFound
		}
		token.UsedAt = sql.NullInt64{Int64: now, Valid: true}
		m.securityTokens[id] = token
		account.EmailVerifiedAt = sql.NullInt64{Int64: now, Valid: true}
		account.UpdatedAt = now
		m.accounts[account.ID] = account
		return token, nil
	}
	return AccountSecurityToken{}, ErrNotFound
}

func (m *Memory) ConsumePasswordResetToken(_ context.Context, tokenHash, passwordHash string, now int64) (AccountSecurityToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, token := range m.securityTokens {
		if token.Type != "password_reset" || token.TokenHash != tokenHash {
			continue
		}
		if token.UsedAt.Valid || token.ExpiresAt <= now {
			return AccountSecurityToken{}, ErrNotFound
		}
		account, ok := m.accounts[token.AccountID]
		if !ok {
			return AccountSecurityToken{}, ErrNotFound
		}
		token.UsedAt = sql.NullInt64{Int64: now, Valid: true}
		m.securityTokens[id] = token
		account.PasswordHash = passwordHash
		account.UpdatedAt = now
		m.accounts[account.ID] = account
		for sessionID, session := range m.sessions {
			if session.AccountID == account.ID {
				delete(m.sessions, sessionID)
			}
		}
		for browserID, browser := range m.trustedBrowsers {
			if browser.AccountID == account.ID {
				delete(m.trustedBrowsers, browserID)
			}
		}
		for otherID, other := range m.securityTokens {
			if other.AccountID == account.ID && other.Type == "password_reset" && !other.UsedAt.Valid {
				other.UsedAt = sql.NullInt64{Int64: now, Valid: true}
				m.securityTokens[otherID] = other
			}
		}
		return token, nil
	}
	return AccountSecurityToken{}, ErrNotFound
}

func (m *Memory) InvalidateAccountSecurityTokens(_ context.Context, accountID, tokenType string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, token := range m.securityTokens {
		if token.AccountID == accountID && token.Type == tokenType && !token.UsedAt.Valid {
			token.UsedAt = sql.NullInt64{Int64: now, Valid: true}
			m.securityTokens[id] = token
		}
	}
	return nil
}

func (m *Memory) GetInstallationByID(_ context.Context, id string) (Installation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	installation, ok := m.installations[id]
	if !ok {
		return Installation{}, ErrNotFound
	}
	return installation, nil
}

func (m *Memory) RevokeInstallation(_ context.Context, installationID, accountID string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	installation, ok := m.installations[installationID]
	if !ok || installation.AccountID != accountID {
		return ErrNotFound
	}
	if installation.Status != "active" || installation.RevokedAt.Valid {
		return ErrConflict
	}
	installation.Status = "revoked"
	installation.RevokedAt = sql.NullInt64{Int64: now, Valid: true}
	installation.UpdatedAt = now
	m.installations[installationID] = installation
	for id, license := range m.licenses {
		if license.InstallationID == installationID && license.Status == "active" {
			license.Status = "revoked"
			license.UpdatedAt = now
			m.licenses[id] = license
		}
	}
	return nil
}

func (m *Memory) MigrateInstallation(_ context.Context, installationID, accountID string, now int64, code ActivationCode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	installation, ok := m.installations[installationID]
	if !ok || installation.AccountID != accountID {
		return ErrNotFound
	}
	if installation.Status != "active" || installation.RevokedAt.Valid {
		return ErrConflict
	}
	for _, existing := range m.activation {
		if existing.CodeHash == code.CodeHash {
			return ErrConflict
		}
	}
	installation.Status = "revoked"
	installation.RevokedAt = sql.NullInt64{Int64: now, Valid: true}
	installation.UpdatedAt = now
	m.installations[installationID] = installation
	for id, license := range m.licenses {
		if license.InstallationID == installationID && license.Status == "active" {
			license.Status = "revoked"
			license.UpdatedAt = now
			m.licenses[id] = license
		}
	}
	m.activation[code.ID] = code
	return nil
}
