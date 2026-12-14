CREATE TABLE IF NOT EXISTS internal_users (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    totp_secret TEXT,
    totp_enabled BIGINT NOT NULL DEFAULT 0,
    role TEXT NOT NULL CHECK (role IN ('viewer', 'operator')),
    is_active BIGINT NOT NULL DEFAULT 1,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_internal_users_email ON internal_users(lower(email));

CREATE TABLE IF NOT EXISTS internal_sessions (
    id TEXT PRIMARY KEY,
    internal_user_id TEXT NOT NULL REFERENCES internal_users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    mfa_verified BIGINT NOT NULL DEFAULT 0,
    expires_at BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    last_used_at BIGINT NOT NULL,
    ip TEXT,
    user_agent TEXT
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_internal_sessions_token_hash ON internal_sessions(token_hash);
CREATE INDEX IF NOT EXISTS idx_internal_sessions_user ON internal_sessions(internal_user_id);
CREATE INDEX IF NOT EXISTS idx_internal_sessions_expires_at ON internal_sessions(expires_at);

ALTER TABLE audit_events ADD COLUMN IF NOT EXISTS actor_internal_user_id TEXT REFERENCES internal_users(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_audit_events_actor_internal_user ON audit_events(actor_internal_user_id);
CREATE INDEX IF NOT EXISTS idx_audit_events_target ON audit_events(target_type, target_id);
