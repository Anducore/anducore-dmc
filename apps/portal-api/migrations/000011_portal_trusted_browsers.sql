CREATE TABLE IF NOT EXISTS trusted_browsers (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    last_used_at BIGINT NOT NULL,
    ip TEXT,
    user_agent TEXT
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_trusted_browsers_token_hash ON trusted_browsers(token_hash);
CREATE INDEX IF NOT EXISTS idx_trusted_browsers_account ON trusted_browsers(account_id);
CREATE INDEX IF NOT EXISTS idx_trusted_browsers_expires_at ON trusted_browsers(expires_at);
