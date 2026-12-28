package store

import (
	"context"
	"strconv"
	"time"
)

// Implementações Postgres dos recursos da Etapa 2: manutenção de assinaturas,
// encerramento de conta, notas de suporte, métricas e sinais de abuso.

func (p *Postgres) ListBillingWebhookEvents(ctx context.Context, unprocessedOnly bool, limit int64) ([]BillingWebhookEvent, error) {
	where := ""
	if unprocessedOnly {
		where = "WHERE processed_at IS NULL"
	}
	rows, err := p.db.QueryContext(ctx, `SELECT event_id, event_type, notification_id, occurred_at, payload_json, processed_at, processing_error, created_at FROM billing_webhook_events `+where+` ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]BillingWebhookEvent, 0)
	for rows.Next() {
		var event BillingWebhookEvent
		if err := rows.Scan(&event.EventID, &event.EventType, &event.NotificationID, &event.OccurredAt, &event.PayloadJSON, &event.ProcessedAt, &event.ProcessingError, &event.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (p *Postgres) ListBillingSubscriptionsForMaintenance(ctx context.Context, now int64) ([]BillingSubscription, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+billingSubscriptionColumns+` FROM billing_subscriptions WHERE (pending_effective_at IS NOT NULL AND pending_effective_at <= $1) OR status='past_due' ORDER BY updated_at`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	subscriptions := make([]BillingSubscription, 0)
	for rows.Next() {
		subscription, err := scanBillingSubscription(rows)
		if err != nil {
			return nil, err
		}
		subscriptions = append(subscriptions, subscription)
	}
	return subscriptions, rows.Err()
}

func (p *Postgres) ListBillingSubscriptionsByStatus(ctx context.Context, statuses []string, limit int64) ([]BillingSubscription, error) {
	if len(statuses) == 0 {
		return nil, nil
	}
	placeholders := ""
	args := make([]any, 0, len(statuses)+1)
	for i, status := range statuses {
		if i > 0 {
			placeholders += ","
		}
		placeholders += `$` + strconv.Itoa(i+1)
		args = append(args, status)
	}
	args = append(args, limit)
	rows, err := p.db.QueryContext(ctx, `SELECT `+billingSubscriptionColumns+` FROM billing_subscriptions WHERE status IN (`+placeholders+`) ORDER BY created_at DESC LIMIT $`+strconv.Itoa(len(statuses)+1), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	subscriptions := make([]BillingSubscription, 0)
	for rows.Next() {
		subscription, err := scanBillingSubscription(rows)
		if err != nil {
			return nil, err
		}
		subscriptions = append(subscriptions, subscription)
	}
	return subscriptions, rows.Err()
}

func (p *Postgres) MarkAccountDeletionRequested(ctx context.Context, accountID, tombstoneEmail string, requestedAt, retentionUntil int64) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return translateErr(err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE accounts SET email=$2, display_name='', password_hash='', totp_secret=NULL, totp_enabled=0, is_active=0, deletion_requested_at=$3, anonymized_at=$3, retention_until=$4, updated_at=$3 WHERE id=$1 AND deletion_requested_at IS NULL`, accountID, tombstoneEmail, requestedAt, retentionUntil)
	if err != nil {
		return translateErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id=$1`, accountID); err != nil {
		return translateErr(err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM trusted_browsers WHERE account_id=$1`, accountID); err != nil {
		return translateErr(err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM account_security_tokens WHERE account_id=$1`, accountID); err != nil {
		return translateErr(err)
	}
	return translateErr(tx.Commit())
}

func (p *Postgres) ListAccountsPastRetention(ctx context.Context, now int64, limit int64) ([]Account, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+accountColumns+` FROM accounts WHERE retention_until IS NOT NULL AND retention_until <= $1 ORDER BY retention_until LIMIT $2`, now, limit)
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

// DeleteAccount remove definitivamente a conta. Todas as linhas dependentes
// têm ON DELETE CASCADE ou SET NULL; antes da remoção os e-mails de resposta
// de pedidos/assinaturas já foram anonimizados na solicitação de exclusão e
// os tickets de suporte são anonimizados aqui — o conteúdo permanece como
// base de conhecimento, sem identificadores pessoais.
func (p *Postgres) DeleteAccount(ctx context.Context, accountID string) error {
	if err := p.AnonymizeAccountSupportTickets(ctx, accountID, time.Now().UnixMilli()); err != nil {
		return translateErr(err)
	}
	result, err := p.db.ExecContext(ctx, `DELETE FROM accounts WHERE id=$1 AND anonymized_at IS NOT NULL`, accountID)
	if err != nil {
		return translateErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) DeleteSessionsByAccount(ctx context.Context, accountID string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM sessions WHERE account_id=$1`, accountID)
	return translateErr(err)
}

func (p *Postgres) CreateSupportNote(ctx context.Context, note SupportNote) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO support_notes (id, account_id, installation_id, internal_user_id, note, created_at) VALUES ($1,$2,$3,$4,$5,$6)`, note.ID, note.AccountID, note.InstallationID, note.InternalUserID, note.Note, note.CreatedAt)
	return translateErr(err)
}

func (p *Postgres) ListSupportNotes(ctx context.Context, accountID string, limit int64) ([]SupportNote, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT n.id, n.account_id, n.installation_id, n.internal_user_id, n.note, n.created_at FROM support_notes n WHERE n.account_id=$1 ORDER BY n.created_at DESC LIMIT $2`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notes := make([]SupportNote, 0)
	for rows.Next() {
		var note SupportNote
		if err := rows.Scan(&note.ID, &note.AccountID, &note.InstallationID, &note.InternalUserID, &note.Note, &note.CreatedAt); err != nil {
			return nil, err
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

func (p *Postgres) AdminCommercialMetrics(ctx context.Context, now int64) (CommercialMetrics, error) {
	var metrics CommercialMetrics
	thirtyDaysAgo := now - 30*24*60*60*1000
	err := p.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM accounts),
		(SELECT COUNT(*) FROM accounts WHERE email_verified_at IS NOT NULL),
		(SELECT COUNT(*) FROM accounts WHERE created_at >= $1),
		(SELECT COUNT(*) FROM installations),
		(SELECT COUNT(*) FROM installations WHERE status='active' AND revoked_at IS NULL),
		(SELECT COUNT(*) FROM billing_subscriptions WHERE status IN ('active','trialing')),
		(SELECT COUNT(*) FROM billing_subscriptions WHERE status='past_due'),
		(SELECT COUNT(*) FROM billing_subscriptions WHERE cancel_at_period_end=1 AND status <> 'canceled'),
		(SELECT COALESCE(SUM(capacity),0) FROM billing_subscriptions WHERE status IN ('active','trialing')),
		(SELECT COUNT(*) FROM billing_orders WHERE status='completed' AND created_at >= $1),
		(SELECT COALESCE(SUM(amount_cents),0) FROM billing_orders WHERE status='completed' AND created_at >= $1),
		(SELECT COUNT(*) FROM promotional_redemptions WHERE expires_at > $1 AND revoked_at IS NULL),
		(SELECT COUNT(*) FROM accounts WHERE deletion_requested_at IS NOT NULL)
	`, thirtyDaysAgo).Scan(
		&metrics.AccountsTotal, &metrics.AccountsVerified, &metrics.AccountsNew30d,
		&metrics.InstallationsTotal, &metrics.InstallationsActive,
		&metrics.SubscriptionsActive, &metrics.SubscriptionsPastDue, &metrics.SubscriptionsCanceling,
		&metrics.CapacityCommercial,
		&metrics.OrdersCompleted30d, &metrics.RevenueCompleted30dCents,
		&metrics.PromoGrantsActive, &metrics.DeletionsPending,
	)
	return metrics, err
}

func (p *Postgres) AdminAbuseSignals(ctx context.Context, now int64) ([]AbuseSignalRow, error) {
	thirtyDaysAgo := now - 30*24*60*60*1000
	rows, err := p.db.QueryContext(ctx, `SELECT
		a.id, a.email,
		(SELECT COUNT(*) FROM installations i WHERE i.account_id=a.id AND i.status='active' AND i.revoked_at IS NULL),
		(SELECT COUNT(*) FROM installations i WHERE i.account_id=a.id AND i.revoked_at IS NOT NULL),
		(SELECT COUNT(*) FROM billing_orders o WHERE o.account_id=a.id AND o.created_at >= $1),
		(SELECT COUNT(*) FROM billing_subscriptions s WHERE s.account_id=a.id AND s.status='past_due'),
		(SELECT COUNT(*) FROM promotional_redemptions g WHERE g.account_id=a.id AND g.redeemed_at >= $1),
		(SELECT COUNT(*) FROM audit_events e WHERE e.actor_account_id=a.id AND e.action LIKE '%_denied' AND e.created_at >= $1)
		FROM accounts a
		WHERE a.anonymized_at IS NULL
		ORDER BY a.created_at DESC`, thirtyDaysAgo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	signals := make([]AbuseSignalRow, 0)
	for rows.Next() {
		var row AbuseSignalRow
		if err := rows.Scan(&row.AccountID, &row.Email, &row.InstallationsActive, &row.InstallationsRevoked, &row.Orders30d, &row.PastDueSubs, &row.PromoRedemptions30d, &row.AuditDenied30d); err != nil {
			return nil, err
		}
		signals = append(signals, row)
	}
	return signals, rows.Err()
}
