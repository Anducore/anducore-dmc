CREATE TABLE IF NOT EXISTS promotional_keys (
    id TEXT PRIMARY KEY,
    code_hash TEXT NOT NULL,
    label TEXT,
    product_code TEXT NOT NULL CHECK (product_code IN ('device','pack10','pack50','pack100','unlimited')),
    unit_quantity BIGINT NOT NULL DEFAULT 1,
    grant_days BIGINT NOT NULL,
    redeem_by BIGINT NOT NULL,
    max_uses BIGINT NOT NULL DEFAULT 1,
    use_count BIGINT NOT NULL DEFAULT 0,
    revoked_at BIGINT,
    reason TEXT,
    created_by TEXT REFERENCES internal_users(id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_promotional_keys_hash ON promotional_keys(code_hash);
CREATE INDEX IF NOT EXISTS idx_promotional_keys_created_by ON promotional_keys(created_by);
CREATE INDEX IF NOT EXISTS idx_promotional_keys_created_at ON promotional_keys(created_at);

CREATE TABLE IF NOT EXISTS promotional_redemptions (
    id TEXT PRIMARY KEY,
    key_id TEXT NOT NULL REFERENCES promotional_keys(id) ON DELETE CASCADE,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    installation_id TEXT NOT NULL REFERENCES installations(id) ON DELETE CASCADE,
    product_code TEXT NOT NULL CHECK (product_code IN ('device','pack10','pack50','pack100','unlimited')),
    capacity BIGINT NOT NULL,
    redeemed_at BIGINT NOT NULL,
    expires_at BIGINT NOT NULL,
    revoked_at BIGINT
);

CREATE INDEX IF NOT EXISTS idx_promotional_redemptions_installation ON promotional_redemptions(installation_id);
CREATE INDEX IF NOT EXISTS idx_promotional_redemptions_account ON promotional_redemptions(account_id);
CREATE INDEX IF NOT EXISTS idx_promotional_redemptions_expires ON promotional_redemptions(expires_at);
