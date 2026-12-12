CREATE TABLE billing_orders (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    installation_id TEXT NOT NULL REFERENCES installations(id) ON DELETE CASCADE,
    product_code TEXT NOT NULL,
    billing_cycle TEXT NOT NULL,
    quantity INTEGER NOT NULL,
    unit_capacity INTEGER NOT NULL,
    amount_cents INTEGER NOT NULL,
    currency TEXT NOT NULL,
    status TEXT NOT NULL,
    provider TEXT NOT NULL,
    provider_transaction_id TEXT UNIQUE,
    checkout_url TEXT,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);

CREATE INDEX idx_billing_orders_account ON billing_orders(account_id, created_at DESC);
CREATE INDEX idx_billing_orders_installation ON billing_orders(installation_id);

CREATE TABLE billing_subscriptions (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    installation_id TEXT NOT NULL REFERENCES installations(id) ON DELETE CASCADE,
    order_id TEXT REFERENCES billing_orders(id) ON DELETE SET NULL,
    provider TEXT NOT NULL,
    provider_subscription_id TEXT NOT NULL UNIQUE,
    provider_customer_id TEXT,
    product_code TEXT NOT NULL,
    billing_cycle TEXT NOT NULL,
    quantity INTEGER NOT NULL,
    unit_capacity INTEGER NOT NULL,
    capacity INTEGER NOT NULL,
    status TEXT NOT NULL,
    current_period_start BIGINT,
    current_period_end BIGINT,
    cancel_at_period_end INTEGER NOT NULL DEFAULT 0,
    canceled_at BIGINT,
    last_event_at BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);

CREATE INDEX idx_billing_subscriptions_account ON billing_subscriptions(account_id, created_at DESC);
CREATE INDEX idx_billing_subscriptions_installation ON billing_subscriptions(installation_id, status);

CREATE TABLE billing_webhook_events (
    event_id TEXT PRIMARY KEY,
    event_type TEXT NOT NULL,
    notification_id TEXT,
    occurred_at BIGINT,
    payload_json TEXT NOT NULL,
    processed_at BIGINT,
    processing_error TEXT,
    created_at BIGINT NOT NULL
);

CREATE INDEX idx_billing_webhook_events_type ON billing_webhook_events(event_type, created_at DESC);
