ALTER TABLE accounts
    ADD COLUMN email_verified_at BIGINT;

CREATE TABLE IF NOT EXISTS account_security_tokens (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    token_hash TEXT NOT NULL,
    expires_at BIGINT NOT NULL,
    used_at BIGINT,
    created_ip TEXT,
    created_at BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_account_security_tokens_hash ON account_security_tokens(type, token_hash);
CREATE INDEX IF NOT EXISTS idx_account_security_tokens_account ON account_security_tokens(account_id, type);
CREATE INDEX IF NOT EXISTS idx_account_security_tokens_expires_at ON account_security_tokens(expires_at);
