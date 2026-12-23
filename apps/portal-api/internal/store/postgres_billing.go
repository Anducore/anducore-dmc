package store

import "context"

const billingOrderColumns = `id, account_id, installation_id, product_code, billing_cycle, quantity, unit_capacity, amount_cents, currency, status, provider, provider_transaction_id, checkout_url, created_at, updated_at`

func scanBillingOrder(row interface{ Scan(...any) error }) (BillingOrder, error) {
	var order BillingOrder
	err := row.Scan(&order.ID, &order.AccountID, &order.InstallationID, &order.ProductCode, &order.BillingCycle, &order.Quantity, &order.UnitCapacity, &order.AmountCents, &order.Currency, &order.Status, &order.Provider, &order.ProviderTransactionID, &order.CheckoutURL, &order.CreatedAt, &order.UpdatedAt)
	return order, translateErr(err)
}

func (p *Postgres) CreateBillingOrder(ctx context.Context, order BillingOrder) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO billing_orders (`+billingOrderColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, order.ID, order.AccountID, order.InstallationID, order.ProductCode, order.BillingCycle, order.Quantity, order.UnitCapacity, order.AmountCents, order.Currency, order.Status, order.Provider, order.ProviderTransactionID, order.CheckoutURL, order.CreatedAt, order.UpdatedAt)
	return translateErr(err)
}

func (p *Postgres) SaveBillingOrder(ctx context.Context, order BillingOrder) error {
	result, err := p.db.ExecContext(ctx, `UPDATE billing_orders SET account_id=$1, installation_id=$2, product_code=$3, billing_cycle=$4, quantity=$5, unit_capacity=$6, amount_cents=$7, currency=$8, status=$9, provider=$10, provider_transaction_id=$11, checkout_url=$12, updated_at=$13 WHERE id=$14`, order.AccountID, order.InstallationID, order.ProductCode, order.BillingCycle, order.Quantity, order.UnitCapacity, order.AmountCents, order.Currency, order.Status, order.Provider, order.ProviderTransactionID, order.CheckoutURL, order.UpdatedAt, order.ID)
	if err != nil {
		return translateErr(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) GetBillingOrderByID(ctx context.Context, id string) (BillingOrder, error) {
	return scanBillingOrder(p.db.QueryRowContext(ctx, `SELECT `+billingOrderColumns+` FROM billing_orders WHERE id=$1`, id))
}

func (p *Postgres) GetBillingOrderByTransactionID(ctx context.Context, transactionID string) (BillingOrder, error) {
	return scanBillingOrder(p.db.QueryRowContext(ctx, `SELECT `+billingOrderColumns+` FROM billing_orders WHERE provider_transaction_id=$1`, transactionID))
}

func (p *Postgres) ListBillingOrders(ctx context.Context, accountID string, limit int64) ([]BillingOrder, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+billingOrderColumns+` FROM billing_orders WHERE account_id=$1 ORDER BY created_at DESC LIMIT $2`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	orders := make([]BillingOrder, 0)
	for rows.Next() {
		order, err := scanBillingOrder(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	return orders, rows.Err()
}

const billingSubscriptionColumns = `id, account_id, installation_id, order_id, provider, provider_subscription_id, provider_customer_id, product_code, billing_cycle, quantity, unit_capacity, capacity, status, current_period_start, current_period_end, cancel_at_period_end, canceled_at, last_event_at, pending_product_code, pending_billing_cycle, pending_quantity, pending_effective_at, past_due_since, last_dunning_reminder_at, created_at, updated_at`

func scanBillingSubscription(row interface{ Scan(...any) error }) (BillingSubscription, error) {
	var subscription BillingSubscription
	err := row.Scan(&subscription.ID, &subscription.AccountID, &subscription.InstallationID, &subscription.OrderID, &subscription.Provider, &subscription.ProviderSubscriptionID, &subscription.ProviderCustomerID, &subscription.ProductCode, &subscription.BillingCycle, &subscription.Quantity, &subscription.UnitCapacity, &subscription.Capacity, &subscription.Status, &subscription.CurrentPeriodStart, &subscription.CurrentPeriodEnd, &subscription.CancelAtPeriodEnd, &subscription.CanceledAt, &subscription.LastEventAt, &subscription.PendingProductCode, &subscription.PendingBillingCycle, &subscription.PendingQuantity, &subscription.PendingEffectiveAt, &subscription.PastDueSince, &subscription.LastDunningReminderAt, &subscription.CreatedAt, &subscription.UpdatedAt)
	return subscription, translateErr(err)
}

func (p *Postgres) UpsertBillingSubscription(ctx context.Context, subscription BillingSubscription) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO billing_subscriptions (`+billingSubscriptionColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26)
	ON CONFLICT(provider_subscription_id) DO UPDATE SET
		account_id=excluded.account_id,
		installation_id=excluded.installation_id,
		order_id=excluded.order_id,
		provider=excluded.provider,
		provider_customer_id=excluded.provider_customer_id,
		product_code=excluded.product_code,
		billing_cycle=excluded.billing_cycle,
		quantity=excluded.quantity,
		unit_capacity=excluded.unit_capacity,
		capacity=excluded.capacity,
		status=excluded.status,
		current_period_start=excluded.current_period_start,
		current_period_end=excluded.current_period_end,
		cancel_at_period_end=excluded.cancel_at_period_end,
		canceled_at=excluded.canceled_at,
		last_event_at=excluded.last_event_at,
		pending_product_code=excluded.pending_product_code,
		pending_billing_cycle=excluded.pending_billing_cycle,
		pending_quantity=excluded.pending_quantity,
		pending_effective_at=excluded.pending_effective_at,
		past_due_since=excluded.past_due_since,
		last_dunning_reminder_at=excluded.last_dunning_reminder_at,
		updated_at=excluded.updated_at
	WHERE billing_subscriptions.last_event_at <= excluded.last_event_at`, subscription.ID, subscription.AccountID, subscription.InstallationID, subscription.OrderID, subscription.Provider, subscription.ProviderSubscriptionID, subscription.ProviderCustomerID, subscription.ProductCode, subscription.BillingCycle, subscription.Quantity, subscription.UnitCapacity, subscription.Capacity, subscription.Status, subscription.CurrentPeriodStart, subscription.CurrentPeriodEnd, subscription.CancelAtPeriodEnd, subscription.CanceledAt, subscription.LastEventAt, subscription.PendingProductCode, subscription.PendingBillingCycle, subscription.PendingQuantity, subscription.PendingEffectiveAt, subscription.PastDueSince, subscription.LastDunningReminderAt, subscription.CreatedAt, subscription.UpdatedAt)
	return translateErr(err)
}

func (p *Postgres) GetBillingSubscriptionByID(ctx context.Context, id string) (BillingSubscription, error) {
	return scanBillingSubscription(p.db.QueryRowContext(ctx, `SELECT `+billingSubscriptionColumns+` FROM billing_subscriptions WHERE id=$1`, id))
}

func (p *Postgres) GetBillingSubscriptionByProviderID(ctx context.Context, providerSubscriptionID string) (BillingSubscription, error) {
	return scanBillingSubscription(p.db.QueryRowContext(ctx, `SELECT `+billingSubscriptionColumns+` FROM billing_subscriptions WHERE provider_subscription_id=$1`, providerSubscriptionID))
}

func (p *Postgres) ListBillingSubscriptions(ctx context.Context, accountID string, limit int64) ([]BillingSubscription, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+billingSubscriptionColumns+` FROM billing_subscriptions WHERE account_id=$1 ORDER BY created_at DESC LIMIT $2`, accountID, limit)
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

func (p *Postgres) ListInstallationBillingSubscriptions(ctx context.Context, installationID string) ([]BillingSubscription, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+billingSubscriptionColumns+` FROM billing_subscriptions WHERE installation_id=$1 ORDER BY created_at DESC`, installationID)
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

func (p *Postgres) CreateBillingWebhookEvent(ctx context.Context, event BillingWebhookEvent) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO billing_webhook_events (event_id, event_type, notification_id, occurred_at, payload_json, processed_at, processing_error, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, event.EventID, event.EventType, event.NotificationID, event.OccurredAt, event.PayloadJSON, event.ProcessedAt, event.ProcessingError, event.CreatedAt)
	return translateErr(err)
}

func (p *Postgres) GetBillingWebhookEvent(ctx context.Context, eventID string) (BillingWebhookEvent, error) {
	var event BillingWebhookEvent
	err := p.db.QueryRowContext(ctx, `SELECT event_id, event_type, notification_id, occurred_at, payload_json, processed_at, processing_error, created_at FROM billing_webhook_events WHERE event_id=$1`, eventID).Scan(&event.EventID, &event.EventType, &event.NotificationID, &event.OccurredAt, &event.PayloadJSON, &event.ProcessedAt, &event.ProcessingError, &event.CreatedAt)
	return event, translateErr(err)
}

func (p *Postgres) MarkBillingWebhookEventProcessed(ctx context.Context, eventID string, processingError string, processedAt int64) error {
	result, err := p.db.ExecContext(ctx, `UPDATE billing_webhook_events SET processed_at=$1, processing_error=NULLIF($2,'') WHERE event_id=$3`, processedAt, processingError, eventID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
