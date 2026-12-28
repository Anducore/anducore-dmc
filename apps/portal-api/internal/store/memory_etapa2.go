package store

import (
	"context"
	"sort"
)

// Implementações em memória dos recursos da Etapa 2 — espelham postgres_etapa2.

func (m *Memory) ListBillingWebhookEvents(_ context.Context, unprocessedOnly bool, limit int64) ([]BillingWebhookEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	events := make([]BillingWebhookEvent, 0)
	for _, event := range m.billingEvents {
		if unprocessedOnly && event.ProcessedAt.Valid {
			continue
		}
		events = append(events, event)
	}
	sort.Slice(events, func(i, j int) bool { return events[i].CreatedAt > events[j].CreatedAt })
	if limit > 0 && int64(len(events)) > limit {
		events = events[:limit]
	}
	return events, nil
}

func (m *Memory) ListBillingSubscriptionsForMaintenance(_ context.Context, now int64) ([]BillingSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	subscriptions := make([]BillingSubscription, 0)
	for _, subscription := range m.billingSubscriptions {
		dueChange := subscription.PendingEffectiveAt.Valid && subscription.PendingEffectiveAt.Int64 <= now
		if dueChange || subscription.Status == "past_due" {
			subscriptions = append(subscriptions, subscription)
		}
	}
	return subscriptions, nil
}

func (m *Memory) ListBillingSubscriptionsByStatus(_ context.Context, statuses []string, limit int64) ([]BillingSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	allowed := map[string]bool{}
	for _, status := range statuses {
		allowed[status] = true
	}
	subscriptions := make([]BillingSubscription, 0)
	for _, subscription := range m.billingSubscriptions {
		if allowed[subscription.Status] {
			subscriptions = append(subscriptions, subscription)
		}
	}
	sort.Slice(subscriptions, func(i, j int) bool { return subscriptions[i].CreatedAt > subscriptions[j].CreatedAt })
	if limit > 0 && int64(len(subscriptions)) > limit {
		subscriptions = subscriptions[:limit]
	}
	return subscriptions, nil
}

func (m *Memory) MarkAccountDeletionRequested(_ context.Context, accountID, tombstoneEmail string, requestedAt, retentionUntil int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	account, ok := m.accounts[accountID]
	if !ok {
		return ErrNotFound
	}
	if account.DeletionRequestedAt.Valid {
		return ErrConflict
	}
	account.Email = tombstoneEmail
	account.DisplayName = ""
	account.PasswordHash = ""
	account.TotpSecret.Valid = false
	account.TotpEnabled = 0
	account.IsActive = 0
	account.DeletionRequestedAt = int64Null(requestedAt, true)
	account.AnonymizedAt = int64Null(requestedAt, true)
	account.RetentionUntil = int64Null(retentionUntil, true)
	account.UpdatedAt = requestedAt
	m.accounts[accountID] = account
	for id, session := range m.sessions {
		if session.AccountID == accountID {
			delete(m.sessions, id)
		}
	}
	for id, browser := range m.trustedBrowsers {
		if browser.AccountID == accountID {
			delete(m.trustedBrowsers, id)
		}
	}
	for id, token := range m.securityTokens {
		if token.AccountID == accountID {
			delete(m.securityTokens, id)
		}
	}
	return nil
}

func (m *Memory) ListAccountsPastRetention(_ context.Context, now int64, limit int64) ([]Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	accounts := make([]Account, 0)
	for _, account := range m.accounts {
		if account.RetentionUntil.Valid && account.RetentionUntil.Int64 <= now {
			accounts = append(accounts, account)
		}
	}
	sort.Slice(accounts, func(i, j int) bool { return accounts[i].RetentionUntil.Int64 < accounts[j].RetentionUntil.Int64 })
	if limit > 0 && int64(len(accounts)) > limit {
		accounts = accounts[:limit]
	}
	return accounts, nil
}

func (m *Memory) DeleteAccount(_ context.Context, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	account, ok := m.accounts[accountID]
	if !ok || !account.AnonymizedAt.Valid {
		return ErrNotFound
	}
	delete(m.accounts, accountID)
	for id, session := range m.sessions {
		if session.AccountID == accountID {
			delete(m.sessions, id)
		}
	}
	for id, browser := range m.trustedBrowsers {
		if browser.AccountID == accountID {
			delete(m.trustedBrowsers, id)
		}
	}
	for id, code := range m.activation {
		if code.AccountID == accountID || (code.CreatedBy.Valid && code.CreatedBy.String == accountID) {
			delete(m.activation, id)
		}
	}
	for id, installation := range m.installations {
		if installation.AccountID == accountID {
			delete(m.installations, id)
			for licID, license := range m.licenses {
				if license.InstallationID == id {
					delete(m.licenses, licID)
				}
			}
		}
	}
	for id, order := range m.billingOrders {
		if order.AccountID == accountID {
			delete(m.billingOrders, id)
		}
	}
	for id, subscription := range m.billingSubscriptions {
		if subscription.AccountID == accountID {
			delete(m.billingSubscriptions, id)
		}
	}
	for id, redemption := range m.promoRedemptions {
		if redemption.AccountID == accountID {
			delete(m.promoRedemptions, id)
		}
	}
	for id, note := range m.supportNotes {
		if note.AccountID == accountID {
			delete(m.supportNotes, id)
		}
	}
	for id, event := range m.auditEvents {
		if event.ActorAccountID.Valid && event.ActorAccountID.String == accountID {
			delete(m.auditEvents, id)
		}
	}
	for id, ticket := range m.supportTickets {
		if ticket.AccountID.Valid && ticket.AccountID.String == accountID {
			ticket.AccountID.Valid = false
			ticket.ContactEmail.Valid = false
			m.supportTickets[id] = ticket
		}
	}
	return nil
}

func (m *Memory) DeleteSessionsByAccount(_ context.Context, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, session := range m.sessions {
		if session.AccountID == accountID {
			delete(m.sessions, id)
		}
	}
	return nil
}

func (m *Memory) CreateSupportNote(_ context.Context, note SupportNote) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.supportNotes == nil {
		m.supportNotes = map[string]SupportNote{}
	}
	m.supportNotes[note.ID] = note
	return nil
}

func (m *Memory) ListSupportNotes(_ context.Context, accountID string, limit int64) ([]SupportNote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	notes := make([]SupportNote, 0)
	for _, note := range m.supportNotes {
		if note.AccountID == accountID {
			notes = append(notes, note)
		}
	}
	sort.Slice(notes, func(i, j int) bool { return notes[i].CreatedAt > notes[j].CreatedAt })
	if limit > 0 && int64(len(notes)) > limit {
		notes = notes[:limit]
	}
	return notes, nil
}

func (m *Memory) AdminCommercialMetrics(_ context.Context, now int64) (CommercialMetrics, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var metrics CommercialMetrics
	thirtyDaysAgo := now - 30*24*60*60*1000
	metrics.AccountsTotal = int64(len(m.accounts))
	for _, account := range m.accounts {
		if account.EmailVerifiedAt.Valid {
			metrics.AccountsVerified++
		}
		if account.CreatedAt >= thirtyDaysAgo {
			metrics.AccountsNew30d++
		}
		if account.DeletionRequestedAt.Valid {
			metrics.DeletionsPending++
		}
	}
	metrics.InstallationsTotal = int64(len(m.installations))
	for _, installation := range m.installations {
		if installation.Status == "active" && !installation.RevokedAt.Valid {
			metrics.InstallationsActive++
		}
	}
	for _, subscription := range m.billingSubscriptions {
		switch subscription.Status {
		case "active", "trialing":
			metrics.SubscriptionsActive++
			metrics.CapacityCommercial += subscription.Capacity
		case "past_due":
			metrics.SubscriptionsPastDue++
		}
		if subscription.CancelAtPeriodEnd == 1 && subscription.Status != "canceled" {
			metrics.SubscriptionsCanceling++
		}
	}
	for _, order := range m.billingOrders {
		if order.Status == "completed" && order.CreatedAt >= thirtyDaysAgo {
			metrics.OrdersCompleted30d++
			metrics.RevenueCompleted30dCents += order.AmountCents
		}
	}
	for _, grant := range m.promoRedemptions {
		if grant.ExpiresAt > now && !grant.RevokedAt.Valid {
			metrics.PromoGrantsActive++
		}
	}
	return metrics, nil
}

func (m *Memory) AdminAbuseSignals(_ context.Context, now int64) ([]AbuseSignalRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	thirtyDaysAgo := now - 30*24*60*60*1000
	signals := make([]AbuseSignalRow, 0)
	for _, account := range m.accounts {
		if account.AnonymizedAt.Valid {
			continue
		}
		row := AbuseSignalRow{AccountID: account.ID, Email: account.Email}
		for _, installation := range m.installations {
			if installation.AccountID != account.ID {
				continue
			}
			if installation.RevokedAt.Valid {
				row.InstallationsRevoked++
			} else if installation.Status == "active" {
				row.InstallationsActive++
			}
		}
		for _, order := range m.billingOrders {
			if order.AccountID == account.ID && order.CreatedAt >= thirtyDaysAgo {
				row.Orders30d++
			}
		}
		for _, subscription := range m.billingSubscriptions {
			if subscription.AccountID == account.ID && subscription.Status == "past_due" {
				row.PastDueSubs++
			}
		}
		for _, redemption := range m.promoRedemptions {
			if redemption.AccountID == account.ID && redemption.RedeemedAt >= thirtyDaysAgo {
				row.PromoRedemptions30d++
			}
		}
		for _, event := range m.auditEvents {
			if event.ActorAccountID.Valid && event.ActorAccountID.String == account.ID && event.CreatedAt >= thirtyDaysAgo && len(event.Action) > 7 && event.Action[len(event.Action)-7:] == "_denied" {
				row.AuditDenied30d++
			}
		}
		signals = append(signals, row)
	}
	return signals, nil
}
