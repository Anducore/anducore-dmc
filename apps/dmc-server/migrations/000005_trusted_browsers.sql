CREATE TABLE trusted_browsers (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    last_used_at INTEGER NOT NULL,
    ip TEXT,
    user_agent TEXT
);

CREATE UNIQUE INDEX idx_trusted_browsers_token_hash ON trusted_browsers(token_hash);
CREATE INDEX idx_trusted_browsers_user_id ON trusted_browsers(user_id);
CREATE INDEX idx_trusted_browsers_expires_at ON trusted_browsers(expires_at);
